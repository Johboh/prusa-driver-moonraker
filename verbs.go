package moonraker

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/fault"
)

// The capabilities this dialect can carry out. Every key is one the published
// vocabulary already names, so a client that drives a Prusa drives a Klipper
// machine with the same words.
const (
	// VerbSendInfo reads the machine's identity and storage roots.
	VerbSendInfo = connectorapi.VerbSendInfo
	// VerbSendFileInfo lists directories and inspects files on Moonraker storage.
	VerbSendFileInfo = connectorapi.VerbSendFileInfo
	// VerbCreateFolder makes a directory on Moonraker storage.
	VerbCreateFolder = connectorapi.VerbCreateFolder
	// VerbDeleteFile deletes a file from Moonraker storage.
	VerbDeleteFile = connectorapi.VerbDeleteFile
	// VerbDeleteFolder deletes a directory from Moonraker storage.
	VerbDeleteFolder = connectorapi.VerbDeleteFolder
	// VerbFileUpload uploads a print file to Moonraker storage.
	VerbFileUpload = connectorapi.VerbFileUpload
	// VerbSendStateInfo reads the machine's state and moves nothing, which is
	// what makes it the verb a conformance run may send.
	VerbSendStateInfo = connectorapi.Capability("core.command.send_state_info")
	// VerbStartPrint starts printing a file on gcodes storage.
	VerbStartPrint = connectorapi.Capability("core.command.start_print")
	// ArgStartPrintPath is the storage-prefixed path passed to start_print.
	ArgStartPrintPath = connectorapi.Capability("core.command.start_print#path")
	// VerbPausePrint pauses the running print.
	VerbPausePrint = connectorapi.Capability("core.command.pause_print")
	// VerbResumePrint resumes a paused print.
	VerbResumePrint = connectorapi.Capability("core.command.resume_print")
	// VerbStopPrint cancels the running print.
	VerbStopPrint = connectorapi.Capability("core.command.stop_print")
	// VerbNozzleTarget sets the hotend's target temperature.
	VerbNozzleTarget = connectorapi.Capability("core.command.set_nozzle_temperature")
	// ArgNozzleTarget is the hotend target, in whole degrees celsius.
	ArgNozzleTarget = connectorapi.Capability("core.command.set_nozzle_temperature#nozzle_temperature")
	// ArgNozzleTool is the head whose target is set, counted from 0 as the
	// head ids under /tools are: 0 is `extruder`, 1 is `extruder1`. Without
	// it, the head printing now.
	ArgNozzleTool = connectorapi.Capability("core.command.set_nozzle_temperature#tool")
	// VerbBedTarget sets the bed's target temperature.
	VerbBedTarget = connectorapi.Capability("core.command.set_bed_temperature")
	// ArgBedTarget is the bed target, in whole degrees celsius.
	ArgBedTarget = connectorapi.Capability("core.command.set_bed_temperature#bed_temperature")
	// VerbHome homes all axes or the axes named in axis.
	VerbHome = connectorapi.Capability("core.command.home")
	// ArgHomeAxis names the axes to home (X, Y, Z, or a combination).
	ArgHomeAxis = connectorapi.Capability("core.command.home#axis")
	// VerbDisableSteppers turns off stepper motor holding current.
	VerbDisableSteppers = connectorapi.Capability("core.command.disable_steppers")
	// VerbMove performs a relative X/Y jog at the given feedrate.
	VerbMove = connectorapi.Capability("core.command.move")
	// ArgMoveFeedrate is the X/Y jog speed in mm/min.
	ArgMoveFeedrate = connectorapi.Capability("core.command.move#feedrate")
	// ArgMoveX is the relative X displacement in mm.
	ArgMoveX = connectorapi.Capability("core.command.move#x")
	// ArgMoveY is the relative Y displacement in mm.
	ArgMoveY = connectorapi.Capability("core.command.move#y")
	// VerbMoveZ performs a relative Z jog at the given feedrate.
	VerbMoveZ = connectorapi.Capability("core.command.move_z")
	// ArgMoveZFeedrate is the Z jog speed in mm/min.
	ArgMoveZFeedrate = connectorapi.Capability("core.command.move_z#feedrate")
	// ArgMoveZDistance is the relative Z displacement in mm.
	ArgMoveZDistance = connectorapi.Capability("core.command.move_z#distance")
	// VerbMoveE performs a relative extruder move at the given feedrate.
	VerbMoveE = connectorapi.Capability("core.command.move_e")
	// ArgMoveEFeedrate is the extruder move speed in mm/min.
	ArgMoveEFeedrate = connectorapi.Capability("core.command.move_e#feedrate")
	// ArgMoveELength is the relative filament displacement in mm.
	ArgMoveELength = connectorapi.Capability("core.command.move_e#length")
)

// The highest target this driver's code will ever pass on, in degrees celsius.
// They are the ceiling and not a machine's answer: a Klipper hotend is
// configured anywhere from 260 to 500, and the machine's own max_temp narrows
// these the moment it is read.
const (
	nozzleCeiling = 500
	bedCeiling    = 200
)

// The feedrate bounds for motion commands, in mm/min. Zero would ask for a move
// that never finishes; maxFeedrate matches the core vocabulary's ceiling.
const (
	minFeedrate = 1
	maxFeedrate = 65535
)

// homeAxes is the closed set of axis combinations accepted by VerbHome.
//
//nolint:gochecknoglobals // descriptor data, read-only after init.
var homeAxes = []string{"X", "Y", "Z", "XY", "XZ", "YZ", "XYZ", "x", "y", "z", "xy", "xz", "yz", "xyz"}

// The Klipper heater names the two temperature verbs address. They are the
// names Klipper's own configuration sections carry, and a machine that renamed
// one reports no such object and is not offered the verb.
const (
	heaterExtruder = "extruder"
	heaterBed      = "heater_bed"
)

// The argument names this dialect's verbs carry, as the vocabulary spells them.
const (
	nozzleArgument   = "nozzle_temperature"
	toolArgument     = "tool"
	bedArgument      = "bed_temperature"
	pathArgument     = "path"
	axisArgument     = "axis"
	feedrateArgument = "feedrate"
	xArgument        = "x"
	yArgument        = "y"
	distanceArgument = "distance"
	lengthArgument   = "length"
)

// feedrateArgumentValue is the speed descriptor shared by move, move_z and
// move_e.
func feedrateArgumentValue() connectorapi.Value {
	return connectorapi.Value{
		Flag:     true,
		Kind:     connectorapi.KindInteger,
		Required: true,
		Min:      minFeedrate,
		HasMin:   true,
		Limit:    maxFeedrate,
		HasLimit: true,
		Unit:     connectorapi.UnitMillimeterPerMinute,
	}
}

// distanceArgumentValue is a millimeter displacement descriptor.
func distanceArgumentValue(required bool) connectorapi.Value {
	return connectorapi.Value{
		Flag:     true,
		Kind:     connectorapi.KindNumber,
		Required: required,
		Unit:     connectorapi.UnitMillimeter,
	}
}

// toolArgumentValue is the head argument of the nozzle verb, from 0 with no
// upper bound. The machine's own list of extruders bounds it in probe.
func toolArgumentValue() connectorapi.Value {
	return connectorapi.Value{Flag: true, Kind: connectorapi.KindInteger, Min: 0, HasMin: true}
}

// temperatureArgument is one heater target's descriptor, bounded from zero to
// the ceiling given.
func temperatureArgument(ceiling float64) connectorapi.Value {
	return connectorapi.Value{
		Flag:     true,
		Kind:     connectorapi.KindInteger,
		Required: true,
		Min:      0,
		HasMin:   true,
		Limit:    ceiling,
		HasLimit: true,
		Unit:     connectorapi.UnitCelsius,
	}
}

// probe is what this machine says it can do, as a tier that narrows the two
// above it.
//
// It carries a key only when the machine reports the Klipper object that
// carries out the verb. A key it leaves out is subtracted, and a key it carries
// is copied from the resolved set so that the intersection changes nothing but
// the heater bounds this function sets on purpose.
func probe(
	available []string, heaters map[string]heaterConfig, extruders int,
	hasGcodes, gcodesWritable bool, resolved connectorapi.Set,
) connectorapi.Set {
	claimed := connectorapi.Set{}

	// Every machine answers a status query, so the one verb that reads and
	// moves nothing needs no object behind it.
	carry(claimed, resolved, VerbSendStateInfo)

	if hasGcodes {
		carry(claimed, resolved, VerbSendInfo, VerbSendFileInfo)

		if gcodesWritable {
			carry(claimed, resolved, VerbCreateFolder, VerbDeleteFile, VerbDeleteFolder, VerbFileUpload)
		}

		if slices.Contains(available, objectVirtualSDCard) {
			carry(claimed, resolved, VerbStartPrint, ArgStartPrintPath)
		}
	}

	// PAUSE, RESUME and CANCEL_PRINT are registered by Klipper's pause_resume
	// section. A machine without it answers the three calls with an error, so
	// offering them would be offering something that cannot happen.
	if slices.Contains(available, objectPauseResume) {
		carry(claimed, resolved, VerbPausePrint, VerbResumePrint, VerbStopPrint)
	}

	hasToolhead := slices.Contains(available, objectToolhead)
	if hasToolhead {
		carry(claimed, resolved,
			VerbHome, ArgHomeAxis,
			VerbDisableSteppers,
			VerbMove, ArgMoveFeedrate, ArgMoveX, ArgMoveY,
			VerbMoveZ, ArgMoveZFeedrate, ArgMoveZDistance,
		)
	}

	if slices.Contains(available, objectExtruder) {
		carryHeater(claimed, resolved, VerbNozzleTarget, ArgNozzleTarget, heaters[heaterExtruder])
		carryTool(claimed, resolved, extruders)

		if hasToolhead {
			carry(claimed, resolved, VerbMoveE, ArgMoveEFeedrate, ArgMoveELength)
		}
	}

	if slices.Contains(available, objectHeaterBed) {
		carryHeater(claimed, resolved, VerbBedTarget, ArgBedTarget, heaters[heaterBed])
	}

	return claimed
}

// carry copies keys from the resolved set into the machine's tier unchanged, so
// that intersecting the two subtracts what the machine did not name and changes
// nothing else.
func carry(into, from connectorapi.Set, keys ...connectorapi.Capability) {
	for _, key := range keys {
		if value, declared := from[key]; declared {
			into[key] = value
		}
	}
}

// carryHeater copies one temperature verb and narrows its argument to the range
// the machine's own configuration declares.
func carryHeater(
	into, from connectorapi.Set,
	verb, argument connectorapi.Capability,
	configured heaterConfig,
) {
	carry(into, from, verb)

	declared, present := from[argument]
	if !present {
		return
	}

	if configured.MaxTemp != nil {
		declared.Limit = *configured.MaxTemp
		declared.HasLimit = true
	}

	if configured.MinTemp != nil {
		declared.Min = *configured.MinTemp
		declared.HasMin = true
	}

	into[argument] = declared
}

// carryTool copies the head argument of the nozzle verb and bounds it to the
// last head the machine lists.
func carryTool(into, from connectorapi.Set, extruders int) {
	declared, present := from[ArgNozzleTool]
	if !present || extruders < 1 {
		return
	}

	declared.Limit = float64(extruders - 1)
	declared.HasLimit = true
	into[ArgNozzleTool] = declared
}

// heaterSections is the two Klipper sections this dialect reads bounds from.
//
//nolint:gochecknoglobals // a fixed list, read-only after init.
var heaterSections = []string{heaterExtruder, heaterBed}

// heaterBounds reads the two heater sections out of the machine's configuration
// dump. A section that is not there, or that this build cannot read, is absent
// rather than a refusal: the bounds narrow a descriptor, so failing to read one
// leaves the ceiling this driver already declared.
func heaterBounds(dumped configDump) map[string]heaterConfig {
	out := make(map[string]heaterConfig, len(heaterSections))

	for _, section := range heaterSections {
		raw, present := dumped.Settings[section]
		if !present {
			continue
		}

		var configured heaterConfig
		if json.Unmarshal(raw, &configured) != nil {
			continue
		}

		out[section] = configured
	}

	return out
}

// methodFor is the JSON-RPC call one verb becomes, and ok is false for a verb
// this dialect sends as gcode instead.
func methodFor(verb connectorapi.Capability) (method string, ok bool) {
	switch verb {
	case VerbPausePrint:
		return methodPrintPause, true
	case VerbResumePrint:
		return methodPrintResume, true
	case VerbStopPrint:
		return methodPrintCancel, true
	default:
		return "", false
	}
}

// gcodeFor is the gcode line one command becomes, for the verbs Moonraker has
// no call of its own for.
//
// SET_HEATER_TEMPERATURE is Klipper's own command and returns as soon as the
// target is set, so a caller is not held for the minutes a heater takes.
func gcodeFor(cmd connectorapi.Command) (string, error) {
	switch cmd.Verb {
	case VerbNozzleTarget:
		return nozzleScript(cmd)
	case VerbBedTarget:
		return heaterScript(heaterBed, cmd.Verb, cmd.Args[bedArgument])
	case VerbHome:
		return homeScript(cmd)
	case VerbDisableSteppers:
		return "M84", nil
	case VerbMove:
		return moveScript(cmd)
	case VerbMoveZ:
		return moveZScript(cmd)
	case VerbMoveE:
		return moveEScript(cmd)
	default:
		return "", fmt.Errorf("moonraker: %s reaches no call and no gcode line", cmd.Verb)
	}
}

// homeScript renders VerbHome as Klipper G28. Klipper's G28 expects axes as
// separate uppercase tokens ("G28 X Y"), unlike compact strings such as "XY".
func homeScript(cmd connectorapi.Command) (string, error) {
	raw, present := cmd.Args[axisArgument]
	if !present || raw == "" {
		return "G28", nil
	}

	var script strings.Builder

	script.WriteString("G28")

	for _, r := range strings.ToUpper(raw) {
		if r != 'X' && r != 'Y' && r != 'Z' {
			return "", connectorapi.ArgumentMalformed.New("home axis must name only X, Y, or Z").
				With(fault.StringParam("verb", cmd.Verb.String()), fault.StringParam("argument", axisArgument))
		}

		script.WriteByte(' ')
		script.WriteRune(r)
	}

	return script.String(), nil
}

// moveScript renders VerbMove as a relative X/Y jog in Klipper G-code.
// x and y are each optional in the descriptor, so at least one must be present.
func moveScript(cmd connectorapi.Command) (string, error) {
	feedrate, ok, err := parseFiniteNumber(cmd.Verb, feedrateArgument, cmd.Args)
	if err != nil {
		return "", err
	}

	if !ok {
		return "", connectorapi.ArgumentMissing.New("move requires feedrate").
			With(fault.StringParam("verb", cmd.Verb.String()), fault.StringParam("argument", feedrateArgument))
	}

	var axes strings.Builder

	if x, hasX, xErr := parseFiniteNumber(cmd.Verb, xArgument, cmd.Args); xErr != nil {
		return "", xErr
	} else if hasX {
		fmt.Fprintf(&axes, " X%.3f", x)
	}

	if y, hasY, yErr := parseFiniteNumber(cmd.Verb, yArgument, cmd.Args); yErr != nil {
		return "", yErr
	} else if hasY {
		fmt.Fprintf(&axes, " Y%.3f", y)
	}

	if axes.Len() == 0 {
		return "", connectorapi.ArgumentMalformed.New("move requires x, y, or both").
			With(fault.StringParam("verb", cmd.Verb.String()))
	}

	return fmt.Sprintf("G91\nG1 F%.0f%s\nG90", feedrate, axes.String()), nil
}

// moveZScript renders VerbMoveZ as a relative Z jog in Klipper G-code.
func moveZScript(cmd connectorapi.Command) (string, error) {
	feedrate, hasFeedrate, err := parseFiniteNumber(cmd.Verb, feedrateArgument, cmd.Args)
	if err != nil {
		return "", err
	}

	if !hasFeedrate {
		return "", connectorapi.ArgumentMissing.New("move_z requires feedrate").
			With(fault.StringParam("verb", cmd.Verb.String()), fault.StringParam("argument", feedrateArgument))
	}

	distance, hasDistance, err := parseFiniteNumber(cmd.Verb, distanceArgument, cmd.Args)
	if err != nil {
		return "", err
	}

	if !hasDistance {
		return "", connectorapi.ArgumentMissing.New("move_z requires distance").
			With(fault.StringParam("verb", cmd.Verb.String()), fault.StringParam("argument", distanceArgument))
	}

	return fmt.Sprintf("G91\nG1 F%.0f Z%.3f\nG90", feedrate, distance), nil
}

// moveEScript renders VerbMoveE as a relative extrusion move in Klipper G-code.
func moveEScript(cmd connectorapi.Command) (string, error) {
	feedrate, hasFeedrate, err := parseFiniteNumber(cmd.Verb, feedrateArgument, cmd.Args)
	if err != nil {
		return "", err
	}

	if !hasFeedrate {
		return "", connectorapi.ArgumentMissing.New("move_e requires feedrate").
			With(fault.StringParam("verb", cmd.Verb.String()), fault.StringParam("argument", feedrateArgument))
	}

	length, hasLength, err := parseFiniteNumber(cmd.Verb, lengthArgument, cmd.Args)
	if err != nil {
		return "", err
	}

	if !hasLength {
		return "", connectorapi.ArgumentMissing.New("move_e requires length").
			With(fault.StringParam("verb", cmd.Verb.String()), fault.StringParam("argument", lengthArgument))
	}

	return fmt.Sprintf("M83\nG1 F%.0f E%.3f", feedrate, length), nil
}

// parseFiniteNumber parses a numeric argument and rejects non-finite values.
func parseFiniteNumber(verb connectorapi.Capability, name string, args map[string]string) (float64, bool, error) {
	raw, present := args[name]
	if !present {
		return 0, false, nil
	}

	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false, connectorapi.ArgumentMalformed.New("expected a finite number").
			With(fault.StringParam("verb", verb.String()), fault.StringParam("argument", name))
	}

	return value, true, nil
}

// heaterScript is one target as Klipper's own command spells it. The host
// refuses anything but a whole number against the descriptor, so a value that
// does not read as one is this driver being reached in a way it was not.
func heaterScript(heater string, verb connectorapi.Capability, target string) (string, error) {
	degrees, err := strconv.Atoi(target)
	if err != nil {
		return "", fmt.Errorf("moonraker: %s takes a whole number of degrees and was given %q", verb, target)
	}

	return "SET_HEATER_TEMPERATURE HEATER=" + heater + " TARGET=" + strconv.Itoa(degrees), nil
}

// nozzleScript is a nozzle target. With a head named, it sets that extruder's
// heater. Without one, it is M104, which Klipper applies to the extruder
// printing now (klippy/kinematics/extruder.py).
func nozzleScript(cmd connectorapi.Command) (string, error) {
	named, present := cmd.Args[toolArgument]
	if !present {
		degrees, err := strconv.Atoi(cmd.Args[nozzleArgument])
		if err != nil {
			return "", fmt.Errorf("moonraker: %s takes a whole number of degrees and was given %q",
				cmd.Verb, cmd.Args[nozzleArgument])
		}

		return "M104 S" + strconv.Itoa(degrees), nil
	}

	tool, err := strconv.Atoi(named)
	if err != nil || tool < 0 {
		return "", fmt.Errorf("moonraker: %s takes a head counted from 0 and was given %q", cmd.Verb, named)
	}

	return heaterScript(extruderName(tool), cmd.Verb, cmd.Args[nozzleArgument])
}
