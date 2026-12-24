package main

import (
	"bytes"
	"errors"
	"flag"
	"strings"
	"testing"
)

func TestRunHelpFlagPrintsUsageWithoutError(t *testing.T) {
	for _, arg := range []string{"-h", "-help"} {
		t.Run(arg, func(t *testing.T) {
			var stdout bytes.Buffer
			if err := runWithWriter([]string{arg}, &stdout); err != nil {
				t.Fatalf("runWithWriter(%q) returned error: %v", arg, err)
			}
			assertUsageText(t, stdout.String())
		})
	}
}

func TestParseFlagsHelpReturnsErrHelp(t *testing.T) {
	_, err := parseFlags([]string{"-h"})
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("parseFlags(-h) error = %v, want flag.ErrHelp", err)
	}
}

func TestRunNoArgsPrintsUsageAndExplainsMissingInput(t *testing.T) {
	var stdout bytes.Buffer
	err := runWithWriter(nil, &stdout)
	if err == nil || !strings.Contains(err.Error(), "input is required") {
		t.Fatalf("runWithWriter(nil) error = %v, want missing input error", err)
	}
	assertUsageText(t, stdout.String())
}

func TestRunUnknownFlagStillFailsWithoutUsage(t *testing.T) {
	var stdout bytes.Buffer
	err := runWithWriter([]string{"-bogus"}, &stdout)
	if err == nil || !strings.Contains(err.Error(), "parse flags") {
		t.Fatalf("runWithWriter(-bogus) error = %v, want parse flags error", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("unexpected stdout for invalid flag: %q", stdout.String())
	}
}

func assertUsageText(t *testing.T, out string) {
	t.Helper()
	for _, want := range []string{
		"Usage:",
		"gomolview -input <structure>",
		"-window",
		"-input",
		"-out",
		"Examples:",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("usage output missing %q:\n%s", want, out)
		}
	}
}
