package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func setupSettings(t *testing.T, file string) {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, key := range []string{"MODEL_PROVIDER", "MODEL_BASE_URL", "MODEL_API_KEY", "MODEL_NAME", "MODEL_TIMEOUT_SECONDS"} {
		// Setenv 注册测试结束时的恢复操作，再删除变量以区分未设置和显式空串。
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	if file != "" {
		if err := os.WriteFile(".env", []byte(file), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSettingsDefaults(t *testing.T) {
	setupSettings(t, "")
	got, err := loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "mock" || got.ModelName != "mock-1" || got.Timeout != 30*time.Second {
		t.Errorf("defaults: provider=%q model=%q timeout=%v", got.Provider, got.ModelName, got.Timeout)
	}
	if got.BaseURL != "" || got.APIKey != "" {
		t.Error("expected empty default address and key")
	}
}

func TestSettingsFile(t *testing.T) {
	setupSettings(t, `MODEL_PROVIDER=openai_compatible
MODEL_BASE_URL=https://models.example.com/v1
MODEL_API_KEY="fake-key=abc"
MODEL_NAME=demo-a
MODEL_TIMEOUT_SECONDS=0.5
`)
	got, err := loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "openai_compatible" || got.BaseURL != "https://models.example.com/v1" ||
		got.APIKey != "fake-key=abc" || got.ModelName != "demo-a" || got.Timeout != 500*time.Millisecond {
		t.Error("file settings did not match the five configured values")
	}
	if _, ok := os.LookupEnv("MODEL_API_KEY"); ok {
		t.Error("file key was copied to the process environment")
	}
}

func TestSettingsEnvironmentOverridesFile(t *testing.T) {
	setupSettings(t, "MODEL_PROVIDER=openai_compatible\nMODEL_NAME=demo-a\nMODEL_TIMEOUT_SECONDS=bad\n")
	t.Setenv("MODEL_PROVIDER", "mock")
	t.Setenv("MODEL_TIMEOUT_SECONDS", "0.5")
	got, err := loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.Provider != "mock" || got.ModelName != "demo-a" || got.Timeout != 500*time.Millisecond {
		t.Errorf("merged: provider=%q model=%q timeout=%v", got.Provider, got.ModelName, got.Timeout)
	}
}

func checkSettingsError(t *testing.T, field string) {
	t.Helper()
	_, err := loadSettings()
	if err == nil || !strings.Contains(err.Error(), field) {
		t.Fatalf("expected error identifying %s", field)
	}
	if strings.Contains(err.Error(), "fake-secret-marker") {
		t.Error("error disclosed the test secret")
	}
}

func TestSettingsMissingCredentials(t *testing.T) {
	t.Run("missing address", func(t *testing.T) {
		setupSettings(t, "")
		t.Setenv("MODEL_PROVIDER", "openai_compatible")
		t.Setenv("MODEL_API_KEY", "fake-secret-marker")
		checkSettingsError(t, "MODEL_BASE_URL")
	})
	t.Run("missing key", func(t *testing.T) {
		setupSettings(t, "")
		t.Setenv("MODEL_PROVIDER", "openai_compatible")
		t.Setenv("MODEL_BASE_URL", "https://models.example.com/v1")
		checkSettingsError(t, "MODEL_API_KEY")
	})
}

func TestSettingsInvalid(t *testing.T) {
	const key = "fake-secret-marker"
	for _, tc := range []struct {
		name, field, value string
	}{
		{"unknown provider", "MODEL_PROVIDER", key},
		{"blank address", "MODEL_BASE_URL", "  "},
		{"empty key overrides file", "MODEL_API_KEY", ""},
		{"blank key", "MODEL_API_KEY", "  "},
		{"invalid timeout", "MODEL_TIMEOUT_SECONDS", key},
		{"zero", "MODEL_TIMEOUT_SECONDS", "0"},
		{"negative", "MODEL_TIMEOUT_SECONDS", "-1"},
		{"not a number", "MODEL_TIMEOUT_SECONDS", "NaN"},
		{"infinite", "MODEL_TIMEOUT_SECONDS", "+Inf"},
		{"below one nanosecond", "MODEL_TIMEOUT_SECONDS", "0.0000000001"},
		{"overflow", "MODEL_TIMEOUT_SECONDS", "1e20"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupSettings(t, "MODEL_PROVIDER=openai_compatible\nMODEL_BASE_URL=https://models.example.com/v1\nMODEL_API_KEY="+key)
			t.Setenv(tc.field, tc.value)
			checkSettingsError(t, tc.field)
		})
	}
}

func TestSettingsMalformedFile(t *testing.T) {
	setupSettings(t, "MODEL_API_KEY=\"fake-secret-marker")
	checkSettingsError(t, ".env")
}
