package moonraker_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	moonraker "github.com/johboh/prusa-driver-moonraker"
	"github.com/johboh/prusa-driver-moonraker/moonrakersim"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

func TestHomeFormatsKlipperG28Scripts(t *testing.T) {
	t.Parallel()

	machine := startMachine(t, moonrakersim.Options{})
	session := connect(t, machine)
	caps, _ := session.Capabilities()

	cases := []struct {
		name   string
		args   map[string]string
		expect string
	}{
		{name: "all axes omitted", args: nil, expect: "G28"},
		{name: "single uppercase axis", args: map[string]string{"axis": "X"}, expect: "G28 X"},
		{name: "combined uppercase axes", args: map[string]string{"axis": "XY"}, expect: "G28 X Y"},
		{name: "combined lowercase axes", args: map[string]string{"axis": "xyz"}, expect: "G28 X Y Z"},
	}

	var want []string
	for _, tc := range cases {
		cmd, err := caps.Validate(connectorapi.Command{
			Verb: moonraker.VerbHome,
			Args: tc.args,
		})
		require.NoError(t, err, tc.name)

		res, err := session.Do(t.Context(), cmd)
		require.NoError(t, err, tc.name)
		require.True(t, res.OK, tc.name)

		want = append(want, tc.expect)
	}

	require.Equal(t, want, machine.Scripts())
}

func TestMoveCommandsFormatKlipperGCode(t *testing.T) {
	t.Parallel()

	machine := startMachine(t, moonrakersim.Options{})
	session := connect(t, machine)
	caps, _ := session.Capabilities()

	commands := []connectorapi.Command{
		{
			Verb: moonraker.VerbMove,
			Args: map[string]string{"feedrate": "3000", "x": "10"},
		},
		{
			Verb: moonraker.VerbMove,
			Args: map[string]string{"feedrate": "3000", "y": "-5.25"},
		},
		{
			Verb: moonraker.VerbMove,
			Args: map[string]string{"feedrate": "2400", "x": "1.5", "y": "2.5"},
		},
		{
			Verb: moonraker.VerbMoveZ,
			Args: map[string]string{"feedrate": "600", "distance": "-10"},
		},
		{
			Verb: moonraker.VerbMoveE,
			Args: map[string]string{"feedrate": "300", "length": "5.5"},
		},
		{
			Verb: moonraker.VerbDisableSteppers,
		},
	}

	for _, raw := range commands {
		cmd, err := caps.Validate(raw)
		require.NoError(t, err)

		res, err := session.Do(t.Context(), cmd)
		require.NoError(t, err)
		require.True(t, res.OK)
	}

	require.Equal(t, []string{
		"G91\nG1 F3000 X10.000\nG90",
		"G91\nG1 F3000 Y-5.250\nG90",
		"G91\nG1 F2400 X1.500 Y2.500\nG90",
		"G91\nG1 F600 Z-10.000\nG90",
		"M83\nG1 F300 E5.500",
		"M84",
	}, machine.Scripts())
}

func TestMoveWithoutAxesIsRefused(t *testing.T) {
	t.Parallel()

	machine := startMachine(t, moonrakersim.Options{})
	session := connect(t, machine)

	_, err := session.Do(t.Context(), connectorapi.Command{
		Verb: moonraker.VerbMove,
		Args: map[string]string{"feedrate": "3000"},
	})
	require.Error(t, err)

	var faultErr *fault.Fault
	require.ErrorAs(t, err, &faultErr)
	require.Equal(t, connectorapi.ArgumentMalformed.Code(), faultErr.Code())
	require.Empty(t, machine.Scripts())
}

func TestMotionCapabilitiesFollowMachineObjects(t *testing.T) {
	t.Parallel()

	t.Run("without toolhead", func(t *testing.T) {
		t.Parallel()

		machine := startMachine(t, moonrakersim.Options{
			Objects: without(moonrakersim.DefaultObjects(), "toolhead"),
		})
		caps, _ := connect(t, machine).Capabilities()

		for _, key := range []connectorapi.Capability{
			moonraker.VerbHome, moonraker.ArgHomeAxis,
			moonraker.VerbDisableSteppers,
			moonraker.VerbMove, moonraker.ArgMoveFeedrate, moonraker.ArgMoveX, moonraker.ArgMoveY,
			moonraker.VerbMoveZ, moonraker.ArgMoveZFeedrate, moonraker.ArgMoveZDistance,
			moonraker.VerbMoveE, moonraker.ArgMoveEFeedrate, moonraker.ArgMoveELength,
		} {
			require.NotContains(t, caps, key, "key %s must be withheld without toolhead", key)
		}
	})

	t.Run("without extruder", func(t *testing.T) {
		t.Parallel()

		machine := startMachine(t, moonrakersim.Options{
			Objects: without(moonrakersim.DefaultObjects(), "extruder"),
		})
		caps, _ := connect(t, machine).Capabilities()

		require.True(t, caps.Has(moonraker.VerbHome))
		require.True(t, caps.Has(moonraker.VerbMove))
		require.True(t, caps.Has(moonraker.VerbMoveZ))
		require.True(t, caps.Has(moonraker.VerbDisableSteppers))
		require.False(t, caps.Has(moonraker.VerbMoveE))
		require.NotContains(t, caps, moonraker.ArgMoveEFeedrate)
		require.NotContains(t, caps, moonraker.ArgMoveELength)
	})
}
