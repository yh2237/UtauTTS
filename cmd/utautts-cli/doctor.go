package main

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"

	"github.com/yh2237/UtauTTS/internal/appinfo"
	"github.com/yh2237/UtauTTS/internal/openjtalk"
	"github.com/yh2237/UtauTTS/internal/plugin"
	"github.com/yh2237/UtauTTS/internal/synth"
	"github.com/yh2237/UtauTTS/internal/voicebank"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

var doctorFlags = map[string]bool{
	"doctor": true, "json": true, "version": true, "voicebank": true,
	"prosody": true, "model-dir": true,
	"openjtalk-engine": true, "openjtalk-dictionary": true,
}

type cliDoctorReport struct {
	Version string           `json:"version"`
	OS      string           `json:"os"`
	Arch    string           `json:"arch"`
	Checks  []cliDoctorCheck `json:"checks"`
}

type cliDoctorCheck struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

func inspectEnvironment(voicePath, modelID string, config synth.RuntimeConfig) (report *cliDoctorReport, runErr error) {
	report = &cliDoctorReport{Version: appinfo.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH, Checks: make([]cliDoctorCheck, 0)}
	add := func(id, path, message string, err error, required bool) {
		status := "ok"
		if err != nil {
			status, message = "warning", err.Error()
			if required {
				status = "error"
				runErr = errors.Join(runErr, cliFailure("unavailable", fmt.Errorf("%s: %w", id, err)))
			}
		}
		report.Checks = append(report.Checks, cliDoctorCheck{ID: id, Status: status, Path: path, Message: message})
	}
	rt, err := synth.NewRuntime(config, nil)
	if err != nil {
		return nil, cliFailure("initialization_error", err)
	}
	defer func() { runErr = errors.Join(runErr, cliFailure("shutdown_error", rt.Close())) }()
	for _, problem := range rt.Catalog.Problems {
		add("catalog", "", "", errors.New(problem), false)
	}
	worldEngine, err := worldrender.ResolveEnginePath()
	add("world_engine", worldEngine, "WORLD library found (not loaded)", err, true)
	modelPath, err := rt.Service.ResolveModel(modelID)
	modelMessage := modelID
	if modelPath == "" && err == nil {
		modelMessage = "no prosody model selected"
	}
	add("model", modelPath, modelMessage, err, true)
	for _, status := range rt.Catalog.RoleStatuses(plugin.RequiredModelRoles()) {
		id := "model_" + status.Kind + "_" + status.Language
		if status.Found {
			add(id, status.Path, status.ID, nil, true)
			continue
		}
		message := fmt.Sprintf("required %s model for %s not found", status.Kind, status.Language)
		if status.DefaultID != "" {
			message += fmt.Sprintf(" (%s)", status.DefaultID)
		}
		add(id, "", message, errors.New(message), true)
	}
	if voicePath == "" {
		add("voicebank", "", "", errors.New("no voicebank selected; use --voicebank to inspect one"), false)
	} else {
		bank, err := voicebank.Inspect(voicePath)
		add("voicebank", voicePath, bank.Name, err, true)
	}
	library, err := openjtalk.ResolveEnginePath(config.OpenJTalkPath)
	if err != nil {
		library = config.OpenJTalkPath
	}
	add("openjtalk_engine", library, "engine library found (not loaded)", err, config.OpenJTalkPath != "")
	dictionary, err := openjtalk.ResolveDictionaryPath(config.OpenJTalkDictionary)
	if err != nil {
		dictionary = config.OpenJTalkDictionary
	}
	add("openjtalk_dictionary", dictionary, "dictionary directory found (contents not validated)", err, config.OpenJTalkDictionary != "")
	return report, runErr
}

func writeDoctor(output io.Writer, report *cliDoctorReport) error {
	var text strings.Builder
	fmt.Fprintf(&text, "%s %s (%s/%s)\n", appinfo.Name(), report.Version, report.OS, report.Arch)
	text.WriteString("status\tcheck\tmessage\tpath\n")
	for _, check := range report.Checks {
		fmt.Fprintf(&text, "%s\t%s\t%s", check.Status, check.ID, check.Message)
		if check.Path != "" {
			fmt.Fprintf(&text, "\t%s", check.Path)
		}
		text.WriteByte('\n')
	}
	fmt.Fprintf(&text, "summary: %s\n", doctorSummary(report.Checks))
	_, err := io.WriteString(output, text.String())
	return err
}

func doctorSummary(checks []cliDoctorCheck) string {
	var errors, warnings int
	for _, check := range checks {
		switch check.Status {
		case "error":
			errors++
		case "warning":
			warnings++
		}
	}
	if errors == 0 && warnings == 0 {
		return "no problems"
	}
	parts := make([]string, 0, 2)
	if errors > 0 {
		parts = append(parts, countLabel(errors, "error"))
	}
	if warnings > 0 {
		parts = append(parts, countLabel(warnings, "warning"))
	}
	return strings.Join(parts, ", ")
}

func countLabel(count int, noun string) string {
	if count == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", count, noun)
}
