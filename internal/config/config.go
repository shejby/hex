package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultAddr    = "127.0.0.1:8080"
	defaultDataDir = "./data"
)

type Config struct {
	Addr     string
	DataDir  string
	Loopback bool
}

// Load reads and validates the process environment.
func Load() (Config, error) {
	return LoadFrom(os.Getenv)
}

// LoadFrom makes environment parsing deterministic and straightforward to test.
func LoadFrom(getenv func(string) string) (Config, error) {
	if getenv == nil {
		return Config{}, errors.New("environment lookup is required")
	}

	addr := strings.TrimSpace(getenv("HEX_ADDR"))
	if addr == "" {
		addr = defaultAddr
	}
	if err := ValidateListenAddress(addr); err != nil {
		return Config{}, fmt.Errorf("HEX_ADDR: %w", err)
	}

	dataDir := strings.TrimSpace(getenv("HEX_DATA_DIR"))
	if dataDir == "" {
		dataDir = defaultDataDir
	}
	absoluteDataDir, err := filepath.Abs(dataDir)
	if err != nil {
		return Config{}, fmt.Errorf("HEX_DATA_DIR: resolve path: %w", err)
	}
	absoluteDataDir = filepath.Clean(absoluteDataDir)
	if absoluteDataDir == string(filepath.Separator) {
		return Config{}, errors.New("HEX_DATA_DIR must not be the filesystem root")
	}
	workingDir, err := os.Getwd()
	if err != nil {
		return Config{}, fmt.Errorf("HEX_DATA_DIR: resolve working directory: %w", err)
	}
	if absoluteDataDir == filepath.Clean(workingDir) {
		return Config{}, errors.New("HEX_DATA_DIR must be a dedicated directory, not the application working directory")
	}

	return Config{
		Addr:     addr,
		DataDir:  absoluteDataDir,
		Loopback: IsLoopbackAddress(addr),
	}, nil
}

// ValidateListenAddress validates host:port syntax without resolving DNS.
func ValidateListenAddress(addr string) error {
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("must be a host:port address: %w", err)
	}
	if portText == "" {
		return errors.New("port is required")
	}
	for _, digit := range portText {
		if digit < '0' || digit > '9' {
			return errors.New("port must contain decimal digits only")
		}
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("port must be an integer between 1 and 65535")
	}
	if host == "" {
		return nil // An empty host intentionally binds all interfaces.
	}
	if !validHost(host) {
		return errors.New("host must be a valid IP address or DNS hostname")
	}
	return nil
}

// IsLoopbackAddress reports whether the listener is restricted to loopback.
func IsLoopbackAddress(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ipHost := host
	if zone := strings.LastIndex(ipHost, "%"); zone >= 0 {
		ipHost = ipHost[:zone]
	}
	ip := net.ParseIP(ipHost)
	return ip != nil && ip.IsLoopback()
}

func validHost(host string) bool {
	ipHost := host
	if zone := strings.LastIndex(ipHost, "%"); zone >= 0 {
		if zone == 0 || zone == len(ipHost)-1 {
			return false
		}
		ipHost = ipHost[:zone]
	}
	if net.ParseIP(ipHost) != nil {
		return true
	}
	if len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, char := range label {
			if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') &&
				(char < '0' || char > '9') && char != '-' {
				return false
			}
		}
	}
	return true
}
