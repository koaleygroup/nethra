// Package config loads Nethra settings from a YAML file, environment
// variables, and explicit overrides. Flags win over the environment, and
// the environment wins over the file.
package config

import (
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/viper"
)

const (
	defaultName              = "nethra"
	defaultLogLevel          = "info"
	defaultLogFormat         = "text"
	defaultAPIHost           = "127.0.0.1"
	defaultAPIPort           = 8787
	defaultHubPort           = 8788
	defaultScanInterval      = 30 * time.Second
	defaultInterfaceRefresh  = 60 * time.Second
	defaultMaxSubnetSize     = 1024
	maxSubnetSizeLimit       = 1 << 20
	defaultSuspectedAfter    = 60 * time.Second
	defaultOfflineAfter      = 90 * time.Second
	defaultMinimumConfidence = 0.40
)

// Config is the resolved process configuration.
type Config struct {
	App            AppConfig
	Daemon         DaemonConfig
	Network        NetworkConfig
	API            APIConfig
	Uplink         UplinkConfig
	Control        ControlConfig
	Presence       PresenceConfig
	Identification IdentificationConfig
	Storage        StorageConfig
	Hub            HubConfig
	Notify         NotifyConfig
}

// NotifyConfig selects optional event destinations. Empty values stay off.
type NotifyConfig struct {
	WebhookURL    string
	TelegramToken string
	TelegramChat  string
}

// StorageConfig selects the SQLite file. An empty path uses the writable default.
type StorageConfig struct {
	Path string
}

// IdentificationConfig selects the OUI file and the confidence floor.
type IdentificationConfig struct {
	Enabled           bool
	OUIDatabase       string
	MinimumConfidence float64
}

// PresenceConfig times the online, suspected, and offline transitions.
type PresenceConfig struct {
	SuspectedAfter time.Duration
	OfflineAfter   time.Duration
}

// AppConfig names the process and selects logging.
type AppConfig struct {
	Name      string
	LogLevel  string
	LogFormat string
}

// DaemonConfig is used by nethra serve. nethra agent ignores PidFile.
type DaemonConfig struct {
	PidFile string
}

// NetworkConfig selects interfaces and the discovery schedule.
type NetworkConfig struct {
	Interfaces InterfaceConfig
	Discovery  DiscoveryConfig
}

// InterfaceConfig filters interfaces. Include is either "auto" or names.
// Exclude always wins.
type InterfaceConfig struct {
	Include []string
	Exclude []string
}

// DiscoveryConfig holds mechanism switches and schedule limits.
// ARP, ICMP, mDNS, and IPv6 default on. DHCP defaults off.
// This build uses InterfaceRefresh and MaxSubnetSize. The mechanism
// switches are stored for the discovery workers.
type DiscoveryConfig struct {
	ARP              bool
	ICMP             bool
	MDNS             bool
	IPv6             bool
	DHCP             bool
	DHCPLeaseFile    string
	ScanInterval     time.Duration
	InterfaceRefresh time.Duration
	MaxSubnetSize    int
}

// APIConfig is the optional HTTP listener on nethra serve.
type APIConfig struct {
	Enabled bool
	Host    string
	Port    int
	Token   string
}

// UplinkConfig points an agent at nethra hub.
type UplinkConfig struct {
	Enabled bool
	URL     string
	Token   string
	AgentID string
}

// HubConfig is used by nethra hub.
type HubConfig struct {
	Host              string
	Port              int
	Token             string // deprecated; ignored for hub HTTP auth
	BootstrapUser     string
	BootstrapPassword string
	Path              string
	Driver            string
	DSN               string
}

// ControlConfig is the local socket the nethra CLI will use when HTTP is off.
type ControlConfig struct {
	Socket string
}

// Overrides replace values after the file and the environment are loaded.
// Empty strings and nil pointers leave the earlier value in place.
type Overrides struct {
	LogLevel      string
	LogFormat     string
	PidFile       *string
	APIEnabled    *bool
	APIHost       string
	APIPort       int
	UplinkEnabled *bool
	UplinkURL     string
	ControlSocket string
}

// Load reads configuration. An empty path searches ./config.yaml,
// ./configs/config.yaml, and /etc/nethra/config.yaml. The returned path is
// empty when only defaults and the environment were used.
func Load(path string, ov Overrides) (Config, string, error) {
	v, used, err := readFile(path)
	if err != nil {
		return Config{}, "", err
	}
	cfg, err := decode(v)
	if err != nil {
		return Config{}, "", err
	}
	if err := applyEnv(&cfg); err != nil {
		return Config{}, "", err
	}
	applyOverrides(&cfg, ov)
	finish(&cfg)
	if err := cfg.Validate(); err != nil {
		return Config{}, "", err
	}
	return cfg, used, nil
}

// APIAddress is host:port, with IPv6 hosts bracketed.
func (c Config) APIAddress() string {
	return net.JoinHostPort(c.API.Host, strconv.Itoa(c.API.Port))
}

// Validate checks the resolved configuration.
func (c Config) Validate() error {
	var errs []error
	if strings.TrimSpace(c.App.Name) == "" {
		errs = append(errs, errors.New("app.name is empty"))
	}
	if strings.ContainsAny(c.App.Name, "\r\n") {
		errs = append(errs, errors.New("app.name must be a single line"))
	}
	if err := parseLogLevel(c.App.LogLevel); err != nil {
		errs = append(errs, err)
	}
	switch c.App.LogFormat {
	case "text", "json":
	default:
		errs = append(errs, fmt.Errorf("app.log_format %q is not supported", c.App.LogFormat))
	}
	if err := validateInclude(c.Network.Interfaces.Include); err != nil {
		errs = append(errs, err)
	}
	if err := validateExclude(c.Network.Interfaces.Exclude); err != nil {
		errs = append(errs, err)
	}
	if c.Network.Discovery.ScanInterval <= 0 {
		errs = append(errs, errors.New("network.discovery.scan_interval must be positive"))
	}
	if c.Network.Discovery.InterfaceRefresh <= 0 {
		errs = append(errs, errors.New("network.discovery.interface_refresh must be positive"))
	}
	if c.Network.Discovery.MaxSubnetSize < 1 || c.Network.Discovery.MaxSubnetSize > maxSubnetSizeLimit {
		errs = append(errs, fmt.Errorf("network.discovery.max_subnet_size must be between 1 and %d", maxSubnetSizeLimit))
	}
	if c.Presence.SuspectedAfter <= 0 {
		errs = append(errs, errors.New("presence.suspected_offline_after must be positive"))
	}
	if c.Presence.OfflineAfter <= 0 {
		errs = append(errs, errors.New("presence.offline_after must be positive"))
	}
	if c.Presence.OfflineAfter < c.Presence.SuspectedAfter {
		errs = append(errs, errors.New("presence.offline_after must be at least presence.suspected_offline_after"))
	}
	if c.Identification.MinimumConfidence < 0 || c.Identification.MinimumConfidence > 1 {
		errs = append(errs, errors.New("identification.classification.minimum_confidence must be between 0 and 1"))
	}
	if strings.TrimSpace(c.API.Host) == "" {
		errs = append(errs, errors.New("api.host is empty"))
	}
	if c.API.Port < 1 || c.API.Port > 65535 {
		errs = append(errs, errors.New("api.port must be between 1 and 65535"))
	}
	if c.Hub.Port < 1 || c.Hub.Port > 65535 {
		errs = append(errs, errors.New("hub.port must be between 1 and 65535"))
	}
	if c.API.Enabled && !LoopbackHost(c.API.Host) && strings.TrimSpace(c.API.Token) == "" {
		errs = append(errs, errors.New("api.token is required when api.host is not loopback"))
	}
	if c.Uplink.Enabled && strings.TrimSpace(c.Uplink.URL) == "" {
		errs = append(errs, errors.New("uplink.url is required when uplink is enabled"))
	}
	if c.Uplink.Enabled && strings.TrimSpace(c.Uplink.Token) == "" {
		errs = append(errs, errors.New("uplink.token is required when uplink is enabled"))
	}
	bootUser := strings.TrimSpace(c.Hub.BootstrapUser)
	bootPass := strings.TrimSpace(c.Hub.BootstrapPassword)
	if (bootUser == "") != (bootPass == "") {
		errs = append(errs, errors.New("hub.bootstrap_user and hub.bootstrap_password must be set together"))
	}
	if strings.TrimSpace(c.Uplink.URL) != "" {
		if err := validateUplinkURL(c.Uplink.URL); err != nil {
			errs = append(errs, err)
		}
	}
	if strings.TrimSpace(c.Daemon.PidFile) == "" {
		errs = append(errs, errors.New("daemon.pid_file is empty"))
	}
	if strings.TrimSpace(c.Control.Socket) == "" {
		errs = append(errs, errors.New("control.socket is empty"))
	}
	return errors.Join(errs...)
}

// LoopbackHost reports whether host is a local bind address.
func LoopbackHost(host string) bool {
	host = strings.TrimSpace(host)
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// DefaultPidFile is the serve pid path when the config leaves it empty.
func DefaultPidFile() string {
	return filepath.Join(runtimeDir(), "nethra.pid")
}

// DefaultControlSocket is the local CLI socket when the config leaves it empty.
func DefaultControlSocket() string {
	return filepath.Join(runtimeDir(), "nethra.sock")
}

// EnvironKeys lists the environment variables Load understands.
func EnvironKeys() []string {
	keys := make([]string, len(envSpecs))
	for i, spec := range envSpecs {
		keys[i] = spec.key
	}
	return keys
}

func runtimeDir() string {
	if dir := strings.TrimSpace(os.Getenv("XDG_RUNTIME_DIR")); dir != "" {
		return filepath.Join(dir, "nethra")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("nethra-%d", os.Getuid()))
}

func readFile(path string) (*viper.Viper, string, error) {
	v := viper.New()
	v.SetConfigType("yaml")
	if path != "" {
		v.SetConfigFile(path)
		if err := v.ReadInConfig(); err != nil {
			return nil, "", fmt.Errorf("read config %s: %w", path, err)
		}
		return v, v.ConfigFileUsed(), nil
	}
	v.SetConfigName("config")
	v.AddConfigPath(".")
	v.AddConfigPath("configs")
	v.AddConfigPath("/etc/nethra")
	if err := v.ReadInConfig(); err != nil {
		var missing viper.ConfigFileNotFoundError
		if errors.As(err, &missing) {
			return v, "", nil
		}
		return nil, "", fmt.Errorf("read config: %w", err)
	}
	return v, v.ConfigFileUsed(), nil
}

func decode(v *viper.Viper) (Config, error) {
	var cfg Config
	var err error
	cfg.App.Name = stringOr(v, "app.name", defaultName)
	cfg.App.LogLevel = stringOr(v, "app.log_level", defaultLogLevel)
	cfg.App.LogFormat = stringOr(v, "app.log_format", defaultLogFormat)
	cfg.Daemon.PidFile = stringOr(v, "daemon.pid_file", "")

	cfg.Network.Interfaces.Include, err = stringSliceOr(v, "network.interfaces.include", []string{"auto"})
	if err != nil {
		return Config{}, err
	}
	cfg.Network.Interfaces.Exclude, err = stringSliceOr(v, "network.interfaces.exclude", []string{"lo"})
	if err != nil {
		return Config{}, err
	}

	cfg.Network.Discovery.ARP, err = boolOr(v, "network.discovery.arp.enabled", true)
	if err != nil {
		return Config{}, err
	}
	cfg.Network.Discovery.ICMP, err = boolOr(v, "network.discovery.icmp.enabled", true)
	if err != nil {
		return Config{}, err
	}
	cfg.Network.Discovery.MDNS, err = boolOr(v, "network.discovery.mdns.enabled", true)
	if err != nil {
		return Config{}, err
	}
	cfg.Network.Discovery.IPv6, err = boolOr(v, "network.discovery.ipv6.enabled", true)
	if err != nil {
		return Config{}, err
	}
	cfg.Network.Discovery.DHCP, err = boolOr(v, "network.discovery.dhcp.enabled", false)
	if err != nil {
		return Config{}, err
	}
	cfg.Network.Discovery.DHCPLeaseFile = stringOr(v, "network.discovery.dhcp.lease_file", "")
	cfg.Network.Discovery.ScanInterval, err = durationOr(v, "network.discovery.scan_interval", defaultScanInterval)
	if err != nil {
		return Config{}, err
	}
	cfg.Network.Discovery.InterfaceRefresh, err = durationOr(v, "network.discovery.interface_refresh", defaultInterfaceRefresh)
	if err != nil {
		return Config{}, err
	}
	cfg.Network.Discovery.MaxSubnetSize, err = intOr(v, "network.discovery.max_subnet_size", defaultMaxSubnetSize)
	if err != nil {
		return Config{}, err
	}
	cfg.Presence.SuspectedAfter, err = durationOr(v, "presence.suspected_offline_after", defaultSuspectedAfter)
	if err != nil {
		return Config{}, err
	}
	cfg.Presence.OfflineAfter, err = durationOr(v, "presence.offline_after", defaultOfflineAfter)
	if err != nil {
		return Config{}, err
	}
	cfg.Identification.Enabled, err = boolOr(v, "identification.enabled", true)
	if err != nil {
		return Config{}, err
	}
	cfg.Identification.OUIDatabase = stringOr(v, "identification.oui_database", "")
	cfg.Identification.MinimumConfidence, err = floatOr(v, "identification.classification.minimum_confidence", defaultMinimumConfidence)
	if err != nil {
		return Config{}, err
	}
	cfg.Storage.Path = stringOr(v, "storage.path", "")
	cfg.Notify.WebhookURL = stringOr(v, "notify.webhook_url", "")
	cfg.Notify.TelegramToken = stringOr(v, "notify.telegram_token", "")
	cfg.Notify.TelegramChat = stringOr(v, "notify.telegram_chat", "")

	cfg.API.Enabled, err = boolOr(v, "api.enabled", false)
	if err != nil {
		return Config{}, err
	}
	cfg.API.Host = stringOr(v, "api.host", defaultAPIHost)
	cfg.API.Port, err = intOr(v, "api.port", defaultAPIPort)
	if err != nil {
		return Config{}, err
	}
	cfg.API.Token = stringOr(v, "api.token", "")

	cfg.Uplink.Enabled, err = boolOr(v, "uplink.enabled", false)
	if err != nil {
		return Config{}, err
	}
	cfg.Uplink.URL = stringOr(v, "uplink.url", "")
	cfg.Uplink.Token = stringOr(v, "uplink.token", "")
	cfg.Uplink.AgentID = stringOr(v, "uplink.agent_id", "")
	cfg.Hub.Host = stringOr(v, "hub.host", defaultAPIHost)
	cfg.Hub.Port, err = intOr(v, "hub.port", defaultHubPort)
	if err != nil {
		return Config{}, err
	}
	cfg.Hub.Token = stringOr(v, "hub.token", "")
	cfg.Hub.BootstrapUser = stringOr(v, "hub.bootstrap_user", "")
	cfg.Hub.BootstrapPassword = stringOr(v, "hub.bootstrap_password", "")
	cfg.Hub.Path = stringOr(v, "hub.storage", "")
	cfg.Hub.Driver = stringOr(v, "hub.driver", "sqlite")
	cfg.Hub.DSN = stringOr(v, "hub.dsn", "")
	cfg.Control.Socket = stringOr(v, "control.socket", "")
	return cfg, nil
}

func applyOverrides(cfg *Config, ov Overrides) {
	if ov.LogLevel != "" {
		cfg.App.LogLevel = ov.LogLevel
	}
	if ov.LogFormat != "" {
		cfg.App.LogFormat = ov.LogFormat
	}
	if ov.PidFile != nil {
		cfg.Daemon.PidFile = *ov.PidFile
	}
	if ov.APIEnabled != nil {
		cfg.API.Enabled = *ov.APIEnabled
	}
	if ov.APIHost != "" {
		cfg.API.Host = ov.APIHost
	}
	if ov.APIPort != 0 {
		cfg.API.Port = ov.APIPort
	}
	if ov.UplinkEnabled != nil {
		cfg.Uplink.Enabled = *ov.UplinkEnabled
	}
	if ov.UplinkURL != "" {
		cfg.Uplink.URL = ov.UplinkURL
	}
	if ov.ControlSocket != "" {
		cfg.Control.Socket = ov.ControlSocket
	}
}

func finish(cfg *Config) {
	cfg.App.Name = strings.TrimSpace(cfg.App.Name)
	if cfg.App.Name == "" {
		cfg.App.Name = defaultName
	}
	cfg.App.LogLevel = strings.ToLower(strings.TrimSpace(cfg.App.LogLevel))
	if cfg.App.LogLevel == "warning" {
		cfg.App.LogLevel = "warn"
	}
	cfg.App.LogFormat = strings.ToLower(strings.TrimSpace(cfg.App.LogFormat))
	cfg.API.Host = strings.TrimSpace(cfg.API.Host)
	if cfg.API.Host == "" {
		cfg.API.Host = defaultAPIHost
	}
	cfg.Uplink.URL = strings.TrimSpace(cfg.Uplink.URL)
	cfg.Uplink.Token = strings.TrimSpace(cfg.Uplink.Token)
	cfg.Uplink.AgentID = strings.TrimSpace(cfg.Uplink.AgentID)
	cfg.Hub.Host = strings.TrimSpace(cfg.Hub.Host)
	if cfg.Hub.Host == "" {
		cfg.Hub.Host = defaultAPIHost
	}
	if cfg.Hub.Port == 0 {
		cfg.Hub.Port = defaultHubPort
	}
	cfg.Hub.Driver = strings.ToLower(strings.TrimSpace(cfg.Hub.Driver))
	if cfg.Hub.Driver == "" || cfg.Hub.Driver == "postgresql" {
		if cfg.Hub.Driver == "postgresql" {
			cfg.Hub.Driver = "postgres"
		} else {
			cfg.Hub.Driver = "sqlite"
		}
	}
	cfg.Daemon.PidFile = strings.TrimSpace(cfg.Daemon.PidFile)
	if cfg.Daemon.PidFile == "" {
		cfg.Daemon.PidFile = DefaultPidFile()
	}
	cfg.Control.Socket = strings.TrimSpace(cfg.Control.Socket)
	if cfg.Control.Socket == "" {
		cfg.Control.Socket = DefaultControlSocket()
	}
	cfg.Network.Interfaces.Include = trimNames(cfg.Network.Interfaces.Include)
	cfg.Network.Interfaces.Exclude = trimNames(cfg.Network.Interfaces.Exclude)
}

func stringOr(v *viper.Viper, key, fallback string) string {
	if !v.IsSet(key) {
		return fallback
	}
	return strings.TrimSpace(v.GetString(key))
}

func boolOr(v *viper.Viper, key string, fallback bool) (bool, error) {
	if !v.IsSet(key) {
		return fallback, nil
	}
	switch value := v.Get(key).(type) {
	case bool:
		return value, nil
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(value))
		if err != nil {
			return false, fmt.Errorf("%s: %w", key, err)
		}
		return parsed, nil
	default:
		return false, fmt.Errorf("%s must be true or false", key)
	}
}

func durationOr(v *viper.Viper, key string, fallback time.Duration) (time.Duration, error) {
	if !v.IsSet(key) {
		return fallback, nil
	}
	switch value := v.Get(key).(type) {
	case string:
		parsed, err := time.ParseDuration(strings.TrimSpace(value))
		if err != nil {
			return 0, fmt.Errorf("%s: %w", key, err)
		}
		return parsed, nil
	case time.Duration:
		return value, nil
	case int, int64, float64, float32:
		return 0, fmt.Errorf("%s must be a duration such as 30s", key)
	default:
		text := strings.TrimSpace(fmt.Sprint(value))
		parsed, err := time.ParseDuration(text)
		if err != nil {
			return 0, fmt.Errorf("%s must be a duration such as 30s", key)
		}
		return parsed, nil
	}
}

func floatOr(v *viper.Viper, key string, fallback float64) (float64, error) {
	if !v.IsSet(key) {
		return fallback, nil
	}
	switch value := v.Get(key).(type) {
	case float64:
		return value, nil
	case float32:
		return float64(value), nil
	case int:
		return float64(value), nil
	case int64:
		return float64(value), nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", key, err)
		}
		return parsed, nil
	default:
		return 0, fmt.Errorf("%s must be a number", key)
	}
}

func intOr(v *viper.Viper, key string, fallback int) (int, error) {
	if !v.IsSet(key) {
		return fallback, nil
	}
	switch value := v.Get(key).(type) {
	case int:
		return value, nil
	case int64:
		return int(value), nil
	case uint64:
		return int(value), nil
	case float64:
		if value != math.Trunc(value) {
			return 0, fmt.Errorf("%s must be a whole number", key)
		}
		return int(value), nil
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return 0, fmt.Errorf("%s: %w", key, err)
		}
		return parsed, nil
	default:
		return 0, fmt.Errorf("%s must be a whole number", key)
	}
}

func stringSliceOr(v *viper.Viper, key string, fallback []string) ([]string, error) {
	if !v.IsSet(key) {
		return append([]string(nil), fallback...), nil
	}
	switch value := v.Get(key).(type) {
	case []string:
		return trimNames(value), nil
	case []any:
		names := make([]string, 0, len(value))
		for _, item := range value {
			text, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%s entries must be names", key)
			}
			names = append(names, text)
		}
		return trimNames(names), nil
	case string:
		return trimNames(strings.Split(value, ",")), nil
	default:
		return trimNames(v.GetStringSlice(key)), nil
	}
}

func trimNames(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	for i, name := range in {
		out[i] = strings.TrimSpace(name)
	}
	return out
}

func validateInclude(include []string) error {
	if len(include) == 0 {
		return errors.New("network.interfaces.include needs auto or at least one interface name")
	}
	auto := false
	named := false
	for _, name := range include {
		if strings.EqualFold(name, "auto") {
			auto = true
			continue
		}
		named = true
		if err := validateIfaceName(name, false); err != nil {
			return fmt.Errorf("network.interfaces.include: %w", err)
		}
	}
	if auto && named {
		return errors.New("network.interfaces.include uses auto or explicit names, not both")
	}
	return nil
}

func validateExclude(exclude []string) error {
	for _, name := range exclude {
		if err := validateIfaceName(name, true); err != nil {
			return fmt.Errorf("network.interfaces.exclude: %w", err)
		}
	}
	return nil
}

func validateIfaceName(name string, rejectAuto bool) error {
	if name == "" {
		return errors.New("interface name is empty")
	}
	if strings.EqualFold(name, "auto") {
		if rejectAuto {
			return errors.New("auto is only valid in the include list")
		}
		return nil
	}
	if len(name) > 15 {
		return fmt.Errorf("interface name %q is longer than 15 characters", name)
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '_' || r == '.' || r == '-' || r == '@':
		default:
			return fmt.Errorf("interface name %q contains %q", name, string(r))
		}
	}
	return nil
}

func validateUplinkURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("uplink.url: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return errors.New("uplink.url scheme must be http or https")
	}
	if parsed.Host == "" {
		return errors.New("uplink.url needs a host")
	}
	return nil
}

func parseLogLevel(level string) error {
	switch level {
	case "debug", "info", "warn", "error":
		return nil
	default:
		return fmt.Errorf("app.log_level %q is not supported", level)
	}
}

type envSpec struct {
	key   string
	apply func(*Config, string) error
}

func applyEnv(cfg *Config) error {
	for _, spec := range envSpecs {
		value, ok := os.LookupEnv(spec.key)
		if !ok {
			continue
		}
		if err := spec.apply(cfg, value); err != nil {
			return fmt.Errorf("%s: %w", spec.key, err)
		}
	}
	return nil
}

func envString(dest *string) func(*Config, string) error {
	return func(_ *Config, value string) error {
		*dest = strings.TrimSpace(value)
		return nil
	}
}

func envBool(dest *bool) func(*Config, string) error {
	return func(_ *Config, value string) error {
		parsed, err := strconv.ParseBool(strings.TrimSpace(value))
		if err != nil {
			return err
		}
		*dest = parsed
		return nil
	}
}

func envDuration(dest *time.Duration) func(*Config, string) error {
	return func(_ *Config, value string) error {
		parsed, err := time.ParseDuration(strings.TrimSpace(value))
		if err != nil {
			return err
		}
		*dest = parsed
		return nil
	}
}

func envInt(dest *int) func(*Config, string) error {
	return func(_ *Config, value string) error {
		parsed, err := strconv.Atoi(strings.TrimSpace(value))
		if err != nil {
			return err
		}
		*dest = parsed
		return nil
	}
}

func envCSV(dest *[]string) func(*Config, string) error {
	return func(_ *Config, value string) error {
		*dest = trimNames(strings.Split(value, ","))
		return nil
	}
}

var envSpecs = []envSpec{
	{key: "NETHRA_APP_NAME", apply: func(cfg *Config, value string) error {
		return envString(&cfg.App.Name)(cfg, value)
	}},
	{key: "NETHRA_APP_LOG_LEVEL", apply: func(cfg *Config, value string) error {
		return envString(&cfg.App.LogLevel)(cfg, value)
	}},
	{key: "NETHRA_APP_LOG_FORMAT", apply: func(cfg *Config, value string) error {
		return envString(&cfg.App.LogFormat)(cfg, value)
	}},
	{key: "NETHRA_DAEMON_PID_FILE", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Daemon.PidFile)(cfg, value)
	}},
	{key: "NETHRA_NETWORK_INTERFACES_INCLUDE", apply: func(cfg *Config, value string) error {
		return envCSV(&cfg.Network.Interfaces.Include)(cfg, value)
	}},
	{key: "NETHRA_NETWORK_INTERFACES_EXCLUDE", apply: func(cfg *Config, value string) error {
		return envCSV(&cfg.Network.Interfaces.Exclude)(cfg, value)
	}},
	{key: "NETHRA_NETWORK_DISCOVERY_ARP_ENABLED", apply: func(cfg *Config, value string) error {
		return envBool(&cfg.Network.Discovery.ARP)(cfg, value)
	}},
	{key: "NETHRA_NETWORK_DISCOVERY_ICMP_ENABLED", apply: func(cfg *Config, value string) error {
		return envBool(&cfg.Network.Discovery.ICMP)(cfg, value)
	}},
	{key: "NETHRA_NETWORK_DISCOVERY_MDNS_ENABLED", apply: func(cfg *Config, value string) error {
		return envBool(&cfg.Network.Discovery.MDNS)(cfg, value)
	}},
	{key: "NETHRA_NETWORK_DISCOVERY_IPV6_ENABLED", apply: func(cfg *Config, value string) error {
		return envBool(&cfg.Network.Discovery.IPv6)(cfg, value)
	}},
	{key: "NETHRA_NETWORK_DISCOVERY_DHCP_ENABLED", apply: func(cfg *Config, value string) error {
		return envBool(&cfg.Network.Discovery.DHCP)(cfg, value)
	}},
	{key: "NETHRA_NETWORK_DISCOVERY_DHCP_LEASE_FILE", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Network.Discovery.DHCPLeaseFile)(cfg, value)
	}},
	{key: "NETHRA_NETWORK_DISCOVERY_SCAN_INTERVAL", apply: func(cfg *Config, value string) error {
		return envDuration(&cfg.Network.Discovery.ScanInterval)(cfg, value)
	}},
	{key: "NETHRA_NETWORK_DISCOVERY_INTERFACE_REFRESH", apply: func(cfg *Config, value string) error {
		return envDuration(&cfg.Network.Discovery.InterfaceRefresh)(cfg, value)
	}},
	{key: "NETHRA_NETWORK_DISCOVERY_MAX_SUBNET_SIZE", apply: func(cfg *Config, value string) error {
		return envInt(&cfg.Network.Discovery.MaxSubnetSize)(cfg, value)
	}},
	{key: "NETHRA_PRESENCE_SUSPECTED_OFFLINE_AFTER", apply: func(cfg *Config, value string) error {
		return envDuration(&cfg.Presence.SuspectedAfter)(cfg, value)
	}},
	{key: "NETHRA_PRESENCE_OFFLINE_AFTER", apply: func(cfg *Config, value string) error {
		return envDuration(&cfg.Presence.OfflineAfter)(cfg, value)
	}},
	{key: "NETHRA_IDENTIFICATION_ENABLED", apply: func(cfg *Config, value string) error {
		return envBool(&cfg.Identification.Enabled)(cfg, value)
	}},
	{key: "NETHRA_IDENTIFICATION_OUI_DATABASE", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Identification.OUIDatabase)(cfg, value)
	}},
	{key: "NETHRA_STORAGE_PATH", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Storage.Path)(cfg, value)
	}},
	{key: "NETHRA_IDENTIFICATION_MINIMUM_CONFIDENCE", apply: func(cfg *Config, value string) error {
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil {
			return err
		}
		cfg.Identification.MinimumConfidence = parsed
		return nil
	}},
	{key: "NETHRA_API_ENABLED", apply: func(cfg *Config, value string) error {
		return envBool(&cfg.API.Enabled)(cfg, value)
	}},
	{key: "NETHRA_API_HOST", apply: func(cfg *Config, value string) error {
		return envString(&cfg.API.Host)(cfg, value)
	}},
	{key: "NETHRA_API_PORT", apply: func(cfg *Config, value string) error {
		return envInt(&cfg.API.Port)(cfg, value)
	}},
	{key: "NETHRA_API_TOKEN", apply: func(cfg *Config, value string) error {
		return envString(&cfg.API.Token)(cfg, value)
	}},
	{key: "NETHRA_UPLINK_ENABLED", apply: func(cfg *Config, value string) error {
		return envBool(&cfg.Uplink.Enabled)(cfg, value)
	}},
	{key: "NETHRA_UPLINK_URL", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Uplink.URL)(cfg, value)
	}},
	{key: "NETHRA_UPLINK_TOKEN", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Uplink.Token)(cfg, value)
	}},
	{key: "NETHRA_UPLINK_AGENT_ID", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Uplink.AgentID)(cfg, value)
	}},
	{key: "NETHRA_HUB_HOST", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Hub.Host)(cfg, value)
	}},
	{key: "NETHRA_HUB_PORT", apply: func(cfg *Config, value string) error {
		return envInt(&cfg.Hub.Port)(cfg, value)
	}},
	{key: "NETHRA_HUB_TOKEN", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Hub.Token)(cfg, value)
	}},
	{key: "NETHRA_HUB_BOOTSTRAP_USER", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Hub.BootstrapUser)(cfg, value)
	}},
	{key: "NETHRA_HUB_BOOTSTRAP_PASSWORD", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Hub.BootstrapPassword)(cfg, value)
	}},
	{key: "NETHRA_HUB_STORAGE", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Hub.Path)(cfg, value)
	}},
	{key: "NETHRA_HUB_DRIVER", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Hub.Driver)(cfg, value)
	}},
	{key: "NETHRA_HUB_DSN", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Hub.DSN)(cfg, value)
	}},
	{key: "NETHRA_CONTROL_SOCKET", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Control.Socket)(cfg, value)
	}},
	{key: "NETHRA_NOTIFY_WEBHOOK_URL", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Notify.WebhookURL)(cfg, value)
	}},
	{key: "NETHRA_NOTIFY_TELEGRAM_TOKEN", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Notify.TelegramToken)(cfg, value)
	}},
	{key: "NETHRA_NOTIFY_TELEGRAM_CHAT", apply: func(cfg *Config, value string) error {
		return envString(&cfg.Notify.TelegramChat)(cfg, value)
	}},
}
