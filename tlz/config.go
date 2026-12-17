/*
	Copyright NetFoundry Inc.

	Licensed under the Apache License, Version 2.0 (the "License");
	you may not use this file except in compliance with the License.
	You may obtain a copy of the License at

	https://www.apache.org/licenses/LICENSE-2.0

	Unless required by applicable law or agreed to in writing, software
	distributed under the License is distributed on an "AS IS" BASIS,
	WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
	See the License for the specific language governing permissions and
	limitations under the License.
*/

package tlz

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The configuration keys ParseConfig reads.
const (
	// MinTlsVersionKey is the configuration key of the minimum TLS version.
	MinTlsVersionKey = "minTLSVersion"

	// MaxTlsVersionKey is the configuration key of the maximum TLS version.
	MaxTlsVersionKey = "maxTLSVersion"

	// CurvePreferencesKey is the configuration key of the key exchange groups, in order of preference.
	CurvePreferencesKey = "curvePreferences"

	// CipherSuitesKey is the configuration key of the TLS 1.2 cipher suites.
	CipherSuitesKey = "cipherSuites"
)

// The configuration names of the supported TLS versions.
const (
	tls12Name = "TLS1.2"
	tls13Name = "TLS1.3"
)

// Config holds the TLS settings an operator can configure. A zero version or an empty list means the
// setting is unset and a default applies.
type Config struct {
	// MinVersion is the lowest TLS version to negotiate, tls.VersionTLS12 or tls.VersionTLS13.
	MinVersion uint16

	// MaxVersion is the highest TLS version to negotiate, tls.VersionTLS12 or tls.VersionTLS13.
	MaxVersion uint16

	// CurvePreferences is the key exchange list, in preference order.
	CurvePreferences []tls.CurveID

	// CipherSuites is the TLS 1.2 cipher suite list. TLS 1.3 ignores it.
	CipherSuites []uint16
}

// namesOnce guards loadNames.
var namesOnce sync.Once

// curvesByName maps each curve name Go reports to its CurveID.
var curvesByName map[string]tls.CurveID

// tls12SuitesByName maps each secure TLS 1.2 cipher suite name Go reports to its ID.
var tls12SuitesByName map[string]uint16

// tls13SuiteNames holds the TLS 1.3 cipher suite names, which cannot be configured.
var tls13SuiteNames map[string]struct{}

// insecureSuiteNames holds the names from tls.InsecureCipherSuites, which are rejected.
var insecureSuiteNames map[string]struct{}

// loadNames builds the curve and cipher suite name tables from the names Go's crypto/tls reports.
func loadNames() {
	curvesByName = map[string]tls.CurveID{}
	for id := 1; id <= math.MaxUint16; id++ {
		curve := tls.CurveID(id)
		name := curve.String()
		if !strings.HasPrefix(name, "CurveID(") {
			curvesByName[name] = curve
		}
	}

	tls12SuitesByName = map[string]uint16{}
	tls13SuiteNames = map[string]struct{}{}
	for _, suite := range tls.CipherSuites() {
		if slices.Contains(suite.SupportedVersions, tls.VersionTLS12) {
			tls12SuitesByName[suite.Name] = suite.ID
		} else {
			tls13SuiteNames[suite.Name] = struct{}{}
		}
	}

	insecureSuiteNames = map[string]struct{}{}
	for _, suite := range tls.InsecureCipherSuites() {
		insecureSuiteNames[suite.Name] = struct{}{}
	}
}

// ParseTlsVersion returns the TLS version for the name TLS1.2 or TLS1.3. Any other name is an error.
func ParseTlsVersion(name string) (uint16, error) {
	switch name {
	case tls12Name:
		return tls.VersionTLS12, nil
	case tls13Name:
		return tls.VersionTLS13, nil
	case "TLS1.0", "TLS1.1":
		return 0, fmt.Errorf("%s is not supported, use %s or %s", name, tls12Name, tls13Name)
	}
	return 0, fmt.Errorf("invalid TLS version [%s], use %s or %s", name, tls12Name, tls13Name)
}

// TlsVersionName returns the configuration name of a TLS version.
func TlsVersionName(version uint16) string {
	switch version {
	case tls.VersionTLS12:
		return tls12Name
	case tls.VersionTLS13:
		return tls13Name
	}
	return fmt.Sprintf("0x%04x", version)
}

// ParseConfig reads minTLSVersion, maxTLSVersion, curvePreferences, and cipherSuites from a configuration
// map. Other keys are ignored. curvePreferences and cipherSuites accept the names Go's crypto/tls uses.
func ParseConfig(src map[interface{}]interface{}) (*Config, error) {
	namesOnce.Do(loadNames)

	result := &Config{}

	var err error
	if result.MinVersion, err = parseVersion(src, MinTlsVersionKey); err != nil {
		return nil, err
	}
	if result.MaxVersion, err = parseVersion(src, MaxTlsVersionKey); err != nil {
		return nil, err
	}

	curveNames, err := parseNames(src, CurvePreferencesKey)
	if err != nil {
		return nil, err
	}
	for _, name := range curveNames {
		curve, found := curvesByName[name]
		if !found {
			return nil, fmt.Errorf("invalid %s value [%s]", CurvePreferencesKey, name)
		}
		result.CurvePreferences = append(result.CurvePreferences, curve)
	}

	suiteNames, err := parseNames(src, CipherSuitesKey)
	if err != nil {
		return nil, err
	}
	for _, name := range suiteNames {
		if _, found := tls13SuiteNames[name]; found {
			return nil, fmt.Errorf("invalid %s value [%s], TLS 1.3 has a fixed cipher suite configuration that cannot be modified", CipherSuitesKey, name)
		}
		if _, found := insecureSuiteNames[name]; found {
			return nil, fmt.Errorf("invalid %s value [%s], the cipher suite is insecure", CipherSuitesKey, name)
		}
		suite, found := tls12SuitesByName[name]
		if !found {
			return nil, fmt.Errorf("invalid %s value [%s]", CipherSuitesKey, name)
		}
		result.CipherSuites = append(result.CipherSuites, suite)
	}

	return result, nil
}

// ParseConfigSection reads the value of a tls configuration section. A section with no value is a defined
// section that sets nothing. Any other value that is not a map is an error.
func ParseConfigSection(section interface{}) (*Config, error) {
	if section == nil {
		return &Config{}, nil
	}
	src, ok := section.(map[interface{}]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid tls section, must be a map, not %T", section)
	}
	return ParseConfig(src)
}

// Section returns the receiver as the value of a tls configuration section, holding each set value by name
// under its key. ParseConfigSection reads it back.
func (self *Config) Section() map[interface{}]interface{} {
	result := map[interface{}]interface{}{}
	if self == nil {
		return result
	}
	if self.MinVersion != 0 {
		result[MinTlsVersionKey] = TlsVersionName(self.MinVersion)
	}
	if self.MaxVersion != 0 {
		result[MaxTlsVersionKey] = TlsVersionName(self.MaxVersion)
	}
	if len(self.CurvePreferences) != 0 {
		names := make([]interface{}, 0, len(self.CurvePreferences))
		for _, curve := range self.CurvePreferences {
			names = append(names, curve.String())
		}
		result[CurvePreferencesKey] = names
	}
	if len(self.CipherSuites) != 0 {
		names := make([]interface{}, 0, len(self.CipherSuites))
		for _, suite := range self.CipherSuites {
			names = append(names, tls.CipherSuiteName(suite))
		}
		result[CipherSuitesKey] = names
	}
	return result
}

// MarshalJSON writes the receiver as a JSON object with the keys and names of a tls configuration section.
func (self *Config) MarshalJSON() ([]byte, error) {
	section := self.Section()
	result := make(map[string]interface{}, len(section))
	for key, value := range section {
		result[key.(string)] = value
	}
	return json.Marshal(result)
}

// UnmarshalJSON reads a JSON object with the keys and names of a tls configuration section. It replaces
// every value of the receiver, and fails on any value ParseConfig rejects.
func (self *Config) UnmarshalJSON(data []byte) error {
	var src map[string]interface{}
	if err := json.Unmarshal(data, &src); err != nil {
		return err
	}
	section := make(map[interface{}]interface{}, len(src))
	for key, value := range src {
		section[key] = value
	}
	parsed, err := ParseConfig(section)
	if err != nil {
		return err
	}
	*self = *parsed
	return nil
}

// parseVersion returns the TLS version named at key, or zero when the key is absent.
func parseVersion(src map[interface{}]interface{}, key string) (uint16, error) {
	value, found := src[key]
	if !found {
		return 0, nil
	}
	name, ok := value.(string)
	if !ok {
		return 0, fmt.Errorf("invalid %s value, must be a string, not %T", key, value)
	}
	version, err := ParseTlsVersion(name)
	if err != nil {
		return 0, fmt.Errorf("invalid %s value: %w", key, err)
	}
	return version, nil
}

// parseNames returns the list of names at key, or nil when the key is absent. An empty list is an error.
func parseNames(src map[interface{}]interface{}, key string) ([]string, error) {
	value, found := src[key]
	if !found {
		return nil, nil
	}
	list, ok := value.([]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid %s value, must be a list of names, not %T", key, value)
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("invalid %s value, the list is empty", key)
	}
	var result []string
	for _, entry := range list {
		name, ok := entry.(string)
		if !ok {
			return nil, fmt.Errorf("invalid %s entry, must be a string, not %T", key, entry)
		}
		result = append(result, name)
	}
	return result, nil
}

// CbcSha1CipherSuites returns the names of the configured cipher suites that use CBC with SHA-1. They
// are accepted, and a caller is expected to warn about each.
func (self *Config) CbcSha1CipherSuites() []string {
	var result []string
	if self == nil {
		return result
	}
	for _, suite := range self.CipherSuites {
		name := tls.CipherSuiteName(suite)
		if strings.HasSuffix(name, "_CBC_SHA") {
			result = append(result, name)
		}
	}
	return result
}

// Merge returns a new Config holding each value of the receiver that is set, and the parent's value for
// each that is not. Neither input is changed.
func (self *Config) Merge(parent *Config) *Config {
	result := &Config{}
	for _, src := range []*Config{parent, self} {
		if src == nil {
			continue
		}
		if src.MinVersion != 0 {
			result.MinVersion = src.MinVersion
		}
		if src.MaxVersion != 0 {
			result.MaxVersion = src.MaxVersion
		}
		if len(src.CurvePreferences) != 0 {
			result.CurvePreferences = slices.Clone(src.CurvePreferences)
		}
		if len(src.CipherSuites) != 0 {
			result.CipherSuites = slices.Clone(src.CipherSuites)
		}
	}
	return result
}

// Apply writes each set value onto target. Unset values leave target as it is.
func (self *Config) Apply(target *tls.Config) {
	if self == nil || target == nil {
		return
	}
	if self.MinVersion != 0 {
		target.MinVersion = self.MinVersion
	}
	if self.MaxVersion != 0 {
		target.MaxVersion = self.MaxVersion
	}
	if len(self.CurvePreferences) != 0 {
		target.CurvePreferences = slices.Clone(self.CurvePreferences)
	}
	if len(self.CipherSuites) != 0 {
		target.CipherSuites = slices.Clone(self.CipherSuites)
	}
}

// Validate checks the effective settings: the minimum version is not above the maximum, a range that
// includes TLS1.2 has a curvePreferences name TLS 1.2 can use, and every configured name is supported by
// this build. Unset values are checked as the built-in TLS1.2 through TLS1.3 range.
func (self *Config) Validate() error {
	if self == nil {
		return nil
	}

	minVersion := self.MinVersion
	if minVersion == 0 {
		minVersion = tls.VersionTLS12
	}
	maxVersion := self.MaxVersion
	if maxVersion == 0 {
		maxVersion = tls.VersionTLS13
	}

	if minVersion > maxVersion {
		return fmt.Errorf("%s [%s] is above %s [%s]", MinTlsVersionKey, TlsVersionName(minVersion), MaxTlsVersionKey, TlsVersionName(maxVersion))
	}

	includesTls12 := minVersion <= tls.VersionTLS12

	if includesTls12 && len(self.CurvePreferences) != 0 && !slices.ContainsFunc(self.CurvePreferences, isClassicalCurve) {
		return fmt.Errorf("%s holds only names that require %s, and the TLS version range includes %s", CurvePreferencesKey, tls13Name, tls12Name)
	}

	checkCurves := len(self.CurvePreferences) != 0
	checkSuites := includesTls12 && len(self.CipherSuites) != 0
	if !checkCurves && !checkSuites {
		return nil
	}

	probeOnce.Do(probe)
	if probeErr != nil {
		return probeErr
	}

	if checkCurves {
		for _, curve := range self.CurvePreferences {
			if _, found := offeredCurves[curve]; !found {
				return fmt.Errorf("invalid %s value [%s], it is not supported by this build", CurvePreferencesKey, curve.String())
			}
		}
	}

	if checkSuites {
		for _, suite := range self.CipherSuites {
			if _, found := offeredSuites[suite]; !found {
				return fmt.Errorf("invalid %s value [%s], it is not supported by this build", CipherSuitesKey, tls.CipherSuiteName(suite))
			}
		}
	}

	return nil
}

// isClassicalCurve returns true for a curve a TLS 1.2 handshake can use, which excludes the ML-KEM names.
func isClassicalCurve(curve tls.CurveID) bool {
	return !strings.Contains(curve.String(), "MLKEM")
}

// probeOnce guards probe.
var probeOnce sync.Once

// probeErr is set when probe could not read a ClientHello.
var probeErr error

// offeredCurves holds the curves this build offers in a ClientHello.
var offeredCurves map[tls.CurveID]struct{}

// offeredSuites holds the cipher suites this build offers in a ClientHello.
var offeredSuites map[uint16]struct{}

// errProbeDone ends the probe handshake once the ClientHello is read.
var errProbeDone = errors.New("tls probe complete")

// probe records the curves and cipher suites this build offers. It starts one in-memory TLS handshake
// whose client offers every known name, and reads the ClientHello the server receives.
func probe() {
	namesOnce.Do(loadNames)

	var curves []tls.CurveID
	for _, curve := range curvesByName {
		curves = append(curves, curve)
	}
	slices.Sort(curves)

	var suites []uint16
	for _, suite := range tls12SuitesByName {
		suites = append(suites, suite)
	}
	slices.Sort(suites)

	clientConfig := &tls.Config{
		ServerName:       "tlz.probe",
		MinVersion:       tls.VersionTLS12,
		MaxVersion:       tls.VersionTLS13,
		CurvePreferences: curves,
		CipherSuites:     suites,
	}

	seen := false
	serverConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
		MaxVersion: tls.VersionTLS13,
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			offeredCurves = map[tls.CurveID]struct{}{}
			for _, curve := range hello.SupportedCurves {
				offeredCurves[curve] = struct{}{}
			}
			offeredSuites = map[uint16]struct{}{}
			for _, suite := range hello.CipherSuites {
				offeredSuites[suite] = struct{}{}
			}
			seen = true
			return nil, errProbeDone
		},
	}

	clientConn, serverConn := net.Pipe()
	deadline := time.Now().Add(10 * time.Second)
	_ = clientConn.SetDeadline(deadline)
	_ = serverConn.SetDeadline(deadline)

	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		_ = tls.Client(clientConn, clientConfig).Handshake()
		_ = clientConn.Close()
	}()

	err := tls.Server(serverConn, serverConfig).Handshake()
	_ = serverConn.Close()
	<-clientDone

	if !seen {
		probeErr = fmt.Errorf("unable to determine the TLS names supported by this build: %w", err)
	}
}

// config holds the process-wide TLS settings SetConfig stored, nil when none are set.
var config atomic.Pointer[Config]

// SetConfig stores the process-wide TLS settings that GetMinTlsVersion, GetMaxTlsVersion,
// GetCurvePreferences, and GetCipherSuites return. Nil restores the built-in values.
func SetConfig(cfg *Config) {
	if cfg == nil {
		config.Store(nil)
		return
	}
	config.Store(cfg.Merge(nil))
}

// GetConfig returns a copy of the process-wide TLS settings. Values never set are unset in the result.
func GetConfig() *Config {
	return config.Load().Merge(nil)
}

// NewTlsConfig returns a tls.Config that holds only the process-wide TLS version range, curve preferences,
// and cipher suites.
func NewTlsConfig() *tls.Config {
	return &tls.Config{
		MinVersion:       GetMinTlsVersion(),
		MaxVersion:       GetMaxTlsVersion(),
		CurvePreferences: GetCurvePreferences(),
		CipherSuites:     GetCipherSuites(),
	}
}

// GetCurvePreferences returns the process-wide curvePreferences, or nil when none are set and Go's
// defaults apply.
func GetCurvePreferences() []tls.CurveID {
	if cfg := config.Load(); cfg != nil {
		return slices.Clone(cfg.CurvePreferences)
	}
	return nil
}
