package moonraker_test

import (
	"testing"

	moonraker "github.com/johboh/prusa-driver-moonraker"
	"github.com/stretchr/testify/require"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
)

// TestTheDeclaredStatesAreSoundAndSendable runs the check the host runs at
// start, and holds every accepted verb to one the driver declares.
func TestTheDeclaredStatesAreSoundAndSendable(t *testing.T) {
	t.Parallel()

	types, err := connectorapi.NewRegistry()
	require.NoError(t, err)

	registration, err := types.Lookup(moonraker.Type)
	require.NoError(t, err)

	set := registration.Dialect().States
	require.Empty(t, set.Problems())
	require.True(t, set.Guarded())

	baseline := (&moonraker.Driver{}).Baseline()

	for _, state := range set.States {
		for _, verb := range state.Accepts {
			require.Truef(t, baseline.Has(verb), "%s accepts %s, which the driver does not declare", state.Name, verb)
		}
	}

	require.False(t, set.Accepted("IDLE", moonraker.VerbPausePrint), "nothing is printing in IDLE")
	require.True(t, set.Accepted("PAUSED", moonraker.VerbResumePrint))
	require.True(t, set.Accepted("IDLE", moonraker.VerbMove))
	require.True(t, set.Accepted("IDLE", moonraker.VerbMoveZ))
	require.True(t, set.Accepted("IDLE", moonraker.VerbHome))
	require.True(t, set.Accepted("IDLE", moonraker.VerbDisableSteppers))
	require.True(t, set.Accepted("PAUSED", moonraker.VerbMoveE))
	require.False(t, set.Accepted("PRINTING", moonraker.VerbMove))
	require.False(t, set.Accepted("PRINTING", moonraker.VerbHome))
	require.False(t, set.Accepted("PAUSED", moonraker.VerbMove))
	require.False(t, set.Accepted("ERROR", moonraker.VerbMove))
}
