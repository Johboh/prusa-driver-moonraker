package moonraker_test

import (
	"context"
	"maps"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	moonraker "github.com/johboh/prusa-driver-moonraker"
	"github.com/johboh/prusa-driver-moonraker/moonrakersim"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi/connectorapitest"
	"github.com/prusa3d/prusa-connect/sdk/driverwire"
	"github.com/prusa3d/prusa-connect/sdk/wirerpc"
)

type wireDriver struct {
	baseline connectorapi.Set
	client   *driverwire.Client
	peer     driverwire.Peer
	gone     <-chan struct{}
}

func (w *wireDriver) Baseline() connectorapi.Set { return w.baseline.Clone() }

func (w *wireDriver) Connect(
	ctx context.Context, endpoint connectorapi.Endpoint, profile connectorapi.Set,
) (connectorapi.Session, error) {
	return w.client.Connect(ctx, w.peer, w.gone, endpoint, profile)
}

type pipePair struct {
	r *os.File
	w *os.File
}

func (p pipePair) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p pipePair) Write(b []byte) (int, error) { return p.w.Write(b) }
func (p pipePair) Close() error {
	_ = p.r.Close()

	return p.w.Close()
}

func moonrakerOverWire(t *testing.T, drv connectorapi.Outbound) connectorapi.Outbound {
	t.Helper()

	h2cR, h2cW, err := os.Pipe()
	require.NoError(t, err)

	c2hR, c2hW, err := os.Pipe()
	require.NoError(t, err)

	hostEnd := pipePair{r: c2hR, w: h2cW}
	childEnd := pipePair{r: h2cR, w: c2hW}

	hostMethods, childMethods := wirerpc.Methods{}, wirerpc.Methods{}

	host, err := wirerpc.NewConn(hostEnd, wirerpc.Options{Role: wirerpc.RoleHost, Methods: hostMethods})
	require.NoError(t, err)

	child, err := wirerpc.NewConn(childEnd, wirerpc.Options{Role: wirerpc.RoleChild, Methods: childMethods})
	require.NoError(t, err)

	client := driverwire.NewClient()
	module := driverwire.NewModule(child, nil)
	require.NoError(t, module.Use(drv))

	maps.Copy(hostMethods, client.Handlers())
	maps.Copy(childMethods, module.Handlers())

	ctx, cancel := context.WithCancel(context.Background())

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		_ = host.Serve(ctx)
	}()

	go func() {
		defer wg.Done()
		_ = child.Serve(ctx)
	}()

	t.Cleanup(func() {
		module.Close()
		cancel()
		_ = hostEnd.Close()
		_ = childEnd.Close()
		wg.Wait()
	})

	return &wireDriver{
		baseline: drv.Baseline(),
		client:   client,
		peer:     host,
		gone:     host.Done(),
	}
}

func TestMoonrakerContractOverDriverWire(t *testing.T) {
	t.Parallel()

	connectorapitest.RunDriverContract(t, func(t *testing.T) connectorapitest.Subject {
		return connectorapitest.Subject{
			Driver:      moonrakerOverWire(t, moonraker.NewDriver(0)),
			Endpoint:    connectorapi.Endpoint{Address: startMachine(t, moonrakersim.Options{}).Address()},
			Connectable: true,
			SafeVerb:    moonraker.VerbSendStateInfo,
		}
	})
}

func TestMoonrakerStorageUploadAndPrintOverDriverWire(t *testing.T) {
	t.Parallel()

	thumbBytes := []byte("\x89PNG\r\n\x1a\nfake-png")
	machine := startMachine(t, moonrakersim.Options{})
	machine.PutFile("projects/part.gcode", []byte("G28\n"))
	machine.PutFile("projects/.thumbs/part-300x300.png", thumbBytes)

	drv := moonrakerOverWire(t, moonraker.NewDriver(0))
	session, err := drv.Connect(t.Context(), connectorapi.Endpoint{
		Address: machine.Address(),
		Options: map[string]string{"vendor": "Sovol", "model": "Klipper", "unit_uid": "sovol-zero"},
	}, drv.Baseline())
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	fs, ok := connectorapi.Files(session)
	require.True(t, ok, "session over driverwire must expose Filesystem")

	storages, err := fs.Storages(t.Context())
	require.NoError(t, err)
	require.Len(t, storages, 1)
	require.Equal(t, "gcodes", storages[0].Name)

	fileListing, err := fs.List(t.Context(), "gcodes/projects/part.gcode")
	require.NoError(t, err)
	require.Equal(t, thumbBytes, fileListing.Directory.Preview)

	fm, ok := connectorapi.Manages(session)
	require.True(t, ok, "session over driverwire must expose FileManager")
	require.NoError(t, fm.CreateFolder(t.Context(), "gcodes/uploads"))

	tr, ok := connectorapi.Uploads(session)
	require.True(t, ok, "session over driverwire must expose Transfers")

	payload := []byte("G28\nG1 X10 Y10\n")
	var progressSeen bool
	err = tr.Send(t.Context(), connectorapi.Upload{
		Path:    "gcodes/uploads/test.gcode",
		Content: memoryContent{data: payload},
		Progress: func(p connectorapi.Progress) {
			if p.Sent > 0 {
				progressSeen = true
			}
		},
	})
	require.NoError(t, err)
	require.True(t, progressSeen)

	stored, exists := machine.FileBytes("uploads/test.gcode")
	require.True(t, exists)
	require.Equal(t, payload, stored)

	res, err := session.Do(t.Context(), connectorapi.Command{
		Verb: moonraker.VerbStartPrint,
		Args: map[string]string{"path": "gcodes/uploads/test.gcode"},
	})
	require.NoError(t, err)
	require.True(t, res.OK)
	require.Equal(t, []string{"uploads/test.gcode"}, machine.StartedFiles())

	require.NoError(t, fm.DeleteFile(t.Context(), "gcodes/uploads/test.gcode"))
	require.NoError(t, fm.DeleteFolder(t.Context(), "gcodes/uploads"))

	for _, cmd := range []connectorapi.Command{
		{Verb: moonraker.VerbHome, Args: map[string]string{"axis": "XY"}},
		{Verb: moonraker.VerbMove, Args: map[string]string{"feedrate": "3000", "x": "10"}},
		{Verb: moonraker.VerbMoveZ, Args: map[string]string{"feedrate": "600", "distance": "5"}},
		{Verb: moonraker.VerbDisableSteppers},
	} {
		moveRes, moveErr := session.Do(t.Context(), cmd)
		require.NoError(t, moveErr)
		require.True(t, moveRes.OK)
	}

	require.Equal(t, []string{
		"G28 X Y",
		"G91\nG1 F3000 X10.000\nG90",
		"G91\nG1 F600 Z5.000\nG90",
		"M84",
	}, machine.Scripts())
}
