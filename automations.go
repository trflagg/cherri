package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type AutomationTrigger struct {
	WFTriggerIdentifier           string
	WFTriggerSerializedParameters map[string]any
	WFTriggerUUID                 string
}

var automationTriggers []AutomationTrigger

var triggerIdentifiers = map[string]string{
	"bluetooth":    "WFBluetoothTrigger",
	"wifi":         "WFWifiTrigger",
	"stageManager": "WFStageManagerTrigger",
	"display":      "WFExternalDisplayTrigger",
	"screenshot":   "WFScreenshotTrigger",
	"battery":      "WFBatteryLevelTrigger",
	"charger":      "WFPlugInTrigger",
	"keyboard":     "WFKeyboardTrigger",
	"carplay":      "WFCarPlayConnectionTrigger",
	"airplaneMode": "WFAirplaneModeTrigger",
	"lowPowerMode": "WFLowPowerModeTrigger",
	"duo":          "WFMultiTaskingArrangementTrigger",
	"app":          "WFAppInFocusTrigger",
}

var validScreenshotLocations = []string{"photos", "files", "clipboard"}
var validStageManagerStates = []string{"on", "off", "both"}
var validWifiConnectionStatus = []string{"joined", "disconnected", "both"}
var validConnectionStatus = []string{"connect", "disconnect", "both"}
var validToggleStates = []string{"on", "off", "both"}
var validDuoScreenStates = []string{"open", "closed", "either"}
var validAppStates = []string{"opened", "closed"}
var teamIdentifierRegex = regexp.MustCompile(`^[A-Z0-9]{10}$`)

func checkTriggerIdentifier(identifier string) {
	if triggerIdentifiers[identifier] == "" {
		var list = makeKeyList("Available triggers:", triggerIdentifiers, identifier)
		parserError(fmt.Sprintf("Invalid trigger identifier '%s'\n\n%s", identifier, list))
	}
}

func collectTrigger() {
	if !strings.Contains(lookAheadUntil('\n'), " ") {
		var collectIdentifier = collectUntil('\n')
		checkTriggerIdentifier(collectIdentifier)

		parserError("Expected trigger parameter(s), got only identifier")
	}

	var collectIdentifier = collectUntil(' ')
	if collectIdentifier == "" {
		parserError("Expected trigger identifier")
	}
	checkTriggerIdentifier(collectIdentifier)

	advance()

	var triggerParams = make(map[string]any)
	switch collectIdentifier {
	case "screenshot":
		var list = valueList{name: "screenshot location", list: &validScreenshotLocations}
		triggerParams["ScreenshotLocations"] = list.parseList('\n')
	case "battery":
		if isChar('>') {
			triggerParams["WFBatteryLevelComparison"] = "rises_above"
		} else if isChar('<') {
			triggerParams["WFBatteryLevelComparison"] = "falls_below"
		}

		var batteryLevel = collectUntil('\n')
		var batteryLevelFloat, err = strconv.ParseFloat(batteryLevel, 64)
		if err != nil {
			parserError("Invalid battery level: " + batteryLevel)
		}
		// -0.01 is to Compensate for battery level being required to be an actual decimal value.
		triggerParams["WFBatteryLevel"] = batteryLevelFloat - 0.01
	case "stageManager":
		var list = valueList{name: "Stage Manager state", list: &validStageManagerStates}
		triggerParams["WFStageManagerType"] = list.parse('\n')
	case "wifi":
		var list = valueList{name: "WiFi connection status", plural: "WiFi connection statuses", list: &validWifiConnectionStatus}
		triggerParams["WFConnectionType"] = list.parse('\n')
	case "bluetooth":
		var list = valueList{name: "Bluetooth connection status", plural: "Bluetooth connection statuses", list: &validConnectionStatus}
		triggerParams["WFBluetoothConnectionType"] = list.parse('\n')
	case "display":
		var list = valueList{name: "display connection status", plural: "display connection statuses", list: &validConnectionStatus}
		triggerParams["WFConnectionType"] = list.parse('\n')
	case "charger":
		var list = valueList{name: "charger connection status", plural: "charger connection statuses", list: &validConnectionStatus}
		triggerParams["WFConnectionType"] = list.parse('\n')
	case "keyboard":
		var list = valueList{name: "keyboard connection status", plural: "keyboard connection statuses", list: &validConnectionStatus}
		triggerParams["WFConnectionType"] = list.parse('\n')
	case "carplay":
		var list = valueList{name: "CarPlay connection status", plural: "CarPlay connection statuses", list: &validConnectionStatus}
		triggerParams["WFCarPlayConnectionType"] = list.parse('\n')
	case "airplaneMode":
		var list = valueList{name: "Airplane Mode state", list: &validToggleStates}
		triggerParams["WFAirplaneModeType"] = list.parse('\n')
	case "lowPowerMode":
		var list = valueList{name: "Low Power Mode state", list: &validToggleStates}
		triggerParams["WFLowPowerModeType"] = list.parse('\n')
	case "duo":
		var list = valueList{name: "Duo screen state", list: &validDuoScreenStates}
		var screenState = list.parse('\n')

		switch screenState {
		case "open":
			triggerParams["WFArrangementMode"] = "ModeA"
		case "closed":
			triggerParams["WFArrangementMode"] = "ModeB"
		case "either":
			triggerParams["WFArrangementMode"] = "Any"
		}
	case "app":
		var list = valueList{name: "app state", list: &validAppStates}
		// Without apps, the user picks them in Shortcuts when they turn the automation on.
		var hasApps = strings.Contains(strings.TrimSpace(lookAheadUntil('\n')), " ")
		var until = '\n'
		if hasApps {
			until = ' '
		}

		// Opened is the default, which Shortcuts writes by leaving WFAppState out.
		if list.parse(until) == "closed" {
			triggerParams["WFAppState"] = "closed"
		}

		if hasApps {
			advance()
			triggerParams["WFSelectedApps"] = collectTriggerApps()
		}
	}

	var triggerUUID = createUUID(&collectIdentifier)

	automationTriggers = append(automationTriggers, AutomationTrigger{
		WFTriggerIdentifier:           triggerIdentifiers[collectIdentifier],
		WFTriggerSerializedParameters: triggerParams,
		WFTriggerUUID:                 triggerUUID,
	})
}

// collectTriggerApps reads comma-separated apps, each a bundle identifier followed by the app's
// team identifier. Shortcuts stores a single app as a dictionary and several as an array.
func collectTriggerApps() any {
	var apps []map[string]any
	for {
		var stop = '\n'
		if strings.Contains(lookAheadUntil('\n'), ",") {
			stop = ','
		}

		var app = strings.Fields(collectUntil(stop))
		if len(app) == 0 || len(app) > 2 {
			parserError("Expected app bundle identifier and team identifier")
		}

		// Shortcuts reads the placeholder team identifier as an Apple app, so a third-party
		// app given without its own resolves to the wrong app.
		var teamID = "0000000000"
		if len(app) == 2 {
			if !teamIdentifierRegex.MatchString(app[1]) {
				parserError(fmt.Sprintf("Invalid team identifier '%s', expected 10 letters or digits", app[1]))
			}
			teamID = app[1]
		}

		apps = append(apps, map[string]any{
			"BundleIdentifier": replaceAppID(app[0]),
			"TeamIdentifier":   teamID,
		})

		if char != ',' {
			break
		}
		advance()
	}

	if len(apps) == 1 {
		return apps[0]
	}
	return apps
}

func printAutomationsDebug() {
	fmt.Println(ansi("## AUTOMATIONS ##", bold))
	for _, trigger := range automationTriggers {
		fmt.Printf("Identifier: %s\nParams: %v\nUUID: %s\n---", trigger.WFTriggerIdentifier, trigger.WFTriggerSerializedParameters, trigger.WFTriggerUUID)
	}
	fmt.Print("\n\n")
}
