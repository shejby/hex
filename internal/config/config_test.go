package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDefaultsToLoopbackAndPrivateDataDirectory(t *testing.T) {
	cfg, err := LoadFrom(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "127.0.0.1:8080" || !cfg.Loopback {
		t.Fatalf("unexpected default listener: %+v", cfg)
	}
	if !filepath.IsAbs(cfg.DataDir) || filepath.Base(cfg.DataDir) != "data" {
		t.Fatalf("data directory is not an absolute ./data path: %q", cfg.DataDir)
	}
}

func TestLoadValidatesAddressAndResolvesDataDirectory(t *testing.T) {
	values := map[string]string{
		"HEX_ADDR":     " [::1]:9090 ",
		"HEX_DATA_DIR": "../hex-private-data",
	}
	cfg, err := LoadFrom(func(key string) string { return values[key] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "[::1]:9090" || !cfg.Loopback {
		t.Fatalf("unexpected listener config: %+v", cfg)
	}
	if !filepath.IsAbs(cfg.DataDir) || filepath.Base(cfg.DataDir) != "hex-private-data" {
		t.Fatalf("unexpected data directory: %q", cfg.DataDir)
	}
}

func TestLoadRejectsFilesystemRootDataDirectory(t *testing.T) {
	_, err := LoadFrom(func(key string) string {
		if key == "HEX_DATA_DIR" {
			return string(filepath.Separator)
		}
		return ""
	})
	if err == nil || !strings.Contains(err.Error(), "filesystem root") {
		t.Fatalf("error = %v, want filesystem root validation", err)
	}
}

func TestLoadRejectsWorkingDirectoryAsDataDirectory(t *testing.T) {
	_, err := LoadFrom(func(key string) string {
		if key == "HEX_DATA_DIR" {
			return "."
		}
		return ""
	})
	if err == nil || !strings.Contains(err.Error(), "dedicated directory") {
		t.Fatalf("error = %v, want dedicated directory validation", err)
	}
}

func TestLoadRequiresEnvironmentLookup(t *testing.T) {
	if _, err := LoadFrom(nil); err == nil {
		t.Fatal("expected nil environment lookup to fail")
	}
}

func TestValidateListenAddress(t *testing.T) {
	tests := []struct {
		addr    string
		wantErr bool
	}{
		{"127.0.0.1:8080", false},
		{"localhost:8080", false},
		{"[::1]:8080", false},
		{"0.0.0.0:8080", false},
		{":8080", false},
		{"hex.local:8080", false},
		{"127.0.0.1", true},
		{"127.0.0.1:", true},
		{"127.0.0.1:0", true},
		{"127.0.0.1:65536", true},
		{"127.0.0.1:abc", true},
		{"127.0.0.1:+8080", true},
		{"bad host:8080", true},
		{"-bad.example:8080", true},
		{"bad-.example:8080", true},
		{"[::1]:bad", true},
	}
	for _, test := range tests {
		t.Run(test.addr, func(t *testing.T) {
			err := ValidateListenAddress(test.addr)
			if (err != nil) != test.wantErr {
				t.Fatalf("ValidateListenAddress(%q) error = %v, wantErr %t", test.addr, err, test.wantErr)
			}
		})
	}
}

func TestIsLoopbackAddress(t *testing.T) {
	tests := []struct {
		addr string
		want bool
	}{
		{"127.0.0.1:8080", true},
		{"[::1]:8080", true},
		{"localhost:8080", true},
		{"0.0.0.0:8080", false},
		{":8080", false},
		{"192.168.1.10:8080", false},
		{"hex.local:8080", false},
	}
	for _, test := range tests {
		if got := IsLoopbackAddress(test.addr); got != test.want {
			t.Errorf("IsLoopbackAddress(%q) = %t, want %t", test.addr, got, test.want)
		}
	}
}
