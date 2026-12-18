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
	"crypto/fips140"
	"crypto/tls"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_ParseConfigSection(t *testing.T) {
	t.Run("a section with no value leaves every key unset", func(t *testing.T) {
		req := require.New(t)

		cfg, err := ParseConfigSection(nil)

		req.NoError(err)
		req.Equal(&Config{}, cfg)
	})

	t.Run("a map section is read", func(t *testing.T) {
		req := require.New(t)
		section := map[interface{}]interface{}{"minTLSVersion": "TLS1.3"}

		cfg, err := ParseConfigSection(section)

		req.NoError(err)
		req.Equal(&Config{MinVersion: tls.VersionTLS13}, cfg)
	})

	t.Run("an invalid value in a map section fails", func(t *testing.T) {
		req := require.New(t)
		section := map[interface{}]interface{}{"minTLSVersion": "TLS1.1"}

		_, err := ParseConfigSection(section)

		req.ErrorContains(err, "TLS1.1")
	})

	t.Run("a section that is not a map fails", func(t *testing.T) {
		req := require.New(t)

		_, err := ParseConfigSection("TLS1.3")

		req.ErrorContains(err, "must be a map")
	})
}

func Test_ParseConfig(t *testing.T) {
	t.Run("an empty map leaves every key unset", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{}

		cfg, err := ParseConfig(src)

		req.NoError(err)
		req.Zero(cfg.MinVersion)
		req.Zero(cfg.MaxVersion)
		req.Nil(cfg.CurvePreferences)
		req.Nil(cfg.CipherSuites)
	})

	t.Run("keys other than the four are ignored", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"handshakeTimeout": "5s"}

		cfg, err := ParseConfig(src)

		req.NoError(err)
		req.Zero(cfg.MinVersion)
	})

	t.Run("all four keys are read", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{
			"minTLSVersion":    "TLS1.2",
			"maxTLSVersion":    "TLS1.3",
			"curvePreferences": []interface{}{"X25519MLKEM768", "X25519", "CurveP256"},
			"cipherSuites": []interface{}{
				"TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384",
				"TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384",
			},
		}

		cfg, err := ParseConfig(src)

		req.NoError(err)
		req.Equal(uint16(tls.VersionTLS12), cfg.MinVersion)
		req.Equal(uint16(tls.VersionTLS13), cfg.MaxVersion)
		req.Equal([]tls.CurveID{tls.X25519MLKEM768, tls.X25519, tls.CurveP256}, cfg.CurvePreferences)
		req.Equal([]uint16{
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
		}, cfg.CipherSuites)
	})

	t.Run("a version that is not a string fails", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"minTLSVersion": 1.3}

		_, err := ParseConfig(src)

		req.ErrorContains(err, "minTLSVersion")
	})

	t.Run("an unknown version name fails", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"maxTLSVersion": "TLS1.4"}

		_, err := ParseConfig(src)

		req.ErrorContains(err, "maxTLSVersion")
		req.ErrorContains(err, "TLS1.4")
	})

	t.Run("TLS1.0 fails", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"minTLSVersion": "TLS1.0"}

		_, err := ParseConfig(src)

		req.ErrorContains(err, "TLS1.0")
	})

	t.Run("TLS1.1 fails", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"maxTLSVersion": "TLS1.1"}

		_, err := ParseConfig(src)

		req.ErrorContains(err, "TLS1.1")
	})

	t.Run("curvePreferences that is not a list fails", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"curvePreferences": "X25519"}

		_, err := ParseConfig(src)

		req.ErrorContains(err, "curvePreferences")
	})

	t.Run("an empty curvePreferences list fails", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"curvePreferences": []interface{}{}}

		_, err := ParseConfig(src)

		req.ErrorContains(err, "curvePreferences")
		req.ErrorContains(err, "empty")
	})

	t.Run("a curvePreferences entry that is not a string fails", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"curvePreferences": []interface{}{29}}

		_, err := ParseConfig(src)

		req.ErrorContains(err, "curvePreferences")
	})

	t.Run("a curve name Go does not use fails", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"curvePreferences": []interface{}{"secp256r1"}}

		_, err := ParseConfig(src)

		req.ErrorContains(err, "secp256r1")
	})

	t.Run("an empty cipherSuites list fails", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"cipherSuites": []interface{}{}}

		_, err := ParseConfig(src)

		req.ErrorContains(err, "cipherSuites")
		req.ErrorContains(err, "empty")
	})

	t.Run("a cipher suite name Go does not use fails", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"cipherSuites": []interface{}{"ECDHE-RSA-AES256-GCM-SHA384"}}

		_, err := ParseConfig(src)

		req.ErrorContains(err, "ECDHE-RSA-AES256-GCM-SHA384")
	})

	t.Run("a TLS 1.3 cipher suite name fails", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"cipherSuites": []interface{}{"TLS_AES_256_GCM_SHA384"}}

		_, err := ParseConfig(src)

		req.ErrorContains(err, "TLS_AES_256_GCM_SHA384")
		req.ErrorContains(err, "TLS 1.3 has a fixed cipher suite configuration that cannot be modified")
	})

	t.Run("an insecure cipher suite name fails", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"cipherSuites": []interface{}{"TLS_RSA_WITH_AES_128_GCM_SHA256"}}

		_, err := ParseConfig(src)

		req.ErrorContains(err, "TLS_RSA_WITH_AES_128_GCM_SHA256")
		req.ErrorContains(err, "insecure")
	})

	t.Run("every TLS 1.2 cipher suite name Go lists as secure is accepted", func(t *testing.T) {
		req := require.New(t)
		var names []interface{}
		for _, suite := range tls.CipherSuites() {
			if suite.SupportedVersions[0] != tls.VersionTLS13 {
				names = append(names, suite.Name)
			}
		}
		src := map[interface{}]interface{}{"cipherSuites": names}

		cfg, err := ParseConfig(src)

		req.NoError(err)
		req.Len(cfg.CipherSuites, len(names))
	})

	t.Run("a CBC with SHA-1 cipher suite name is accepted and reported", func(t *testing.T) {
		req := require.New(t)
		src := map[interface{}]interface{}{"cipherSuites": []interface{}{
			"TLS_ECDHE_RSA_WITH_AES_256_CBC_SHA",
			"TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384",
		}}

		cfg, err := ParseConfig(src)

		req.NoError(err)
		req.Equal([]string{"TLS_ECDHE_RSA_WITH_AES_256_CBC_SHA"}, cfg.CbcSha1CipherSuites())
	})
}

func Test_Config_Merge(t *testing.T) {
	t.Run("a set key wins over the parent", func(t *testing.T) {
		req := require.New(t)
		section := &Config{MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.X25519MLKEM768}}
		root := &Config{MinVersion: tls.VersionTLS12, CurvePreferences: []tls.CurveID{tls.X25519}}

		merged := section.Merge(root)

		req.Equal(uint16(tls.VersionTLS13), merged.MinVersion)
		req.Equal([]tls.CurveID{tls.X25519MLKEM768}, merged.CurvePreferences)
	})

	t.Run("an unset key takes the parent value, each key on its own", func(t *testing.T) {
		req := require.New(t)
		section := &Config{CurvePreferences: []tls.CurveID{tls.X25519MLKEM768}}
		root := &Config{
			MinVersion:   tls.VersionTLS13,
			MaxVersion:   tls.VersionTLS13,
			CipherSuites: []uint16{tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384},
		}

		merged := section.Merge(root)

		req.Equal(uint16(tls.VersionTLS13), merged.MinVersion)
		req.Equal(uint16(tls.VersionTLS13), merged.MaxVersion)
		req.Equal([]tls.CurveID{tls.X25519MLKEM768}, merged.CurvePreferences)
		req.Equal([]uint16{tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384}, merged.CipherSuites)
	})

	t.Run("neither input is changed", func(t *testing.T) {
		req := require.New(t)
		section := &Config{}
		root := &Config{MinVersion: tls.VersionTLS13, CipherSuites: []uint16{tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384}}

		merged := section.Merge(root)
		merged.CipherSuites[0] = tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256

		req.Zero(section.MinVersion)
		req.Nil(section.CipherSuites)
		req.Equal([]uint16{tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384}, root.CipherSuites)
	})

	t.Run("a nil section takes every parent value", func(t *testing.T) {
		req := require.New(t)
		var section *Config
		root := &Config{MinVersion: tls.VersionTLS13}

		merged := section.Merge(root)

		req.Equal(uint16(tls.VersionTLS13), merged.MinVersion)
	})

	t.Run("a nil parent leaves the section as it is", func(t *testing.T) {
		req := require.New(t)
		section := &Config{MaxVersion: tls.VersionTLS12}

		merged := section.Merge(nil)

		req.Equal(uint16(tls.VersionTLS12), merged.MaxVersion)
		req.Zero(merged.MinVersion)
	})
}

func Test_Config_Apply(t *testing.T) {
	t.Run("set keys overwrite the target", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{
			MinVersion:       tls.VersionTLS13,
			MaxVersion:       tls.VersionTLS13,
			CurvePreferences: []tls.CurveID{tls.X25519MLKEM768},
			CipherSuites:     []uint16{tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384},
		}
		target := &tls.Config{MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12}

		cfg.Apply(target)

		req.Equal(uint16(tls.VersionTLS13), target.MinVersion)
		req.Equal(uint16(tls.VersionTLS13), target.MaxVersion)
		req.Equal([]tls.CurveID{tls.X25519MLKEM768}, target.CurvePreferences)
		req.Equal([]uint16{tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384}, target.CipherSuites)
	})

	t.Run("unset keys leave the target as it is", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{MinVersion: tls.VersionTLS13}
		target := &tls.Config{
			MinVersion:       tls.VersionTLS12,
			MaxVersion:       tls.VersionTLS13,
			CurvePreferences: []tls.CurveID{tls.X25519},
			CipherSuites:     []uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256},
		}

		cfg.Apply(target)

		req.Equal(uint16(tls.VersionTLS13), target.MinVersion)
		req.Equal(uint16(tls.VersionTLS13), target.MaxVersion)
		req.Equal([]tls.CurveID{tls.X25519}, target.CurvePreferences)
		req.Equal([]uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256}, target.CipherSuites)
	})

	t.Run("a nil config leaves the target as it is", func(t *testing.T) {
		req := require.New(t)
		var cfg *Config
		target := &tls.Config{MinVersion: tls.VersionTLS12}

		cfg.Apply(target)

		req.Equal(uint16(tls.VersionTLS12), target.MinVersion)
	})
}

func Test_SetConfig(t *testing.T) {
	t.Run("a process that never sets a config keeps the built-in values", func(t *testing.T) {
		req := require.New(t)
		SetConfig(nil)

		current := GetConfig()

		req.Equal(uint16(tls.VersionTLS12), GetMinTlsVersion())
		req.Equal(uint16(tls.VersionTLS13), GetMaxTlsVersion())
		req.Nil(GetCurvePreferences())
		req.Contains(GetCipherSuites(), tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305)
		req.Zero(current.MinVersion)
		req.Nil(current.CipherSuites)
	})

	t.Run("set values are returned by the getters", func(t *testing.T) {
		req := require.New(t)
		t.Cleanup(resetConfig)
		cfg := &Config{
			MinVersion:       tls.VersionTLS13,
			MaxVersion:       tls.VersionTLS13,
			CurvePreferences: []tls.CurveID{tls.X25519MLKEM768},
			CipherSuites:     []uint16{tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384},
		}

		SetConfig(cfg)

		req.Equal(uint16(tls.VersionTLS13), GetMinTlsVersion())
		req.Equal(uint16(tls.VersionTLS13), GetMaxTlsVersion())
		req.Equal([]tls.CurveID{tls.X25519MLKEM768}, GetCurvePreferences())
		req.Equal([]uint16{tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384}, GetCipherSuites())
		req.Equal(cfg, GetConfig())
	})

	t.Run("an unset key keeps its built-in value", func(t *testing.T) {
		req := require.New(t)
		t.Cleanup(resetConfig)
		cfg := &Config{MinVersion: tls.VersionTLS13}

		SetConfig(cfg)

		req.Equal(uint16(tls.VersionTLS13), GetMinTlsVersion())
		req.Equal(uint16(tls.VersionTLS13), GetMaxTlsVersion())
		req.Nil(GetCurvePreferences())
		req.Contains(GetCipherSuites(), tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305)
	})

	t.Run("a later change to the caller's config does not reach the stored one", func(t *testing.T) {
		req := require.New(t)
		t.Cleanup(resetConfig)
		cfg := &Config{CipherSuites: []uint16{tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384}}
		SetConfig(cfg)

		cfg.CipherSuites[0] = tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256

		req.Equal([]uint16{tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384}, GetCipherSuites())
	})
}

func resetConfig() {
	SetConfig(nil)
}

func Test_NewTlsConfig(t *testing.T) {
	t.Run("a process that never sets a config gets the built-in values", func(t *testing.T) {
		req := require.New(t)
		defer resetConfig()
		SetConfig(nil)

		tlsConfig := NewTlsConfig()

		req.Equal(uint16(tls.VersionTLS12), tlsConfig.MinVersion)
		req.Equal(uint16(tls.VersionTLS13), tlsConfig.MaxVersion)
		req.Nil(tlsConfig.CurvePreferences)
		req.Equal(GetCipherSuites(), tlsConfig.CipherSuites)
	})

	t.Run("a set config supplies all four values", func(t *testing.T) {
		req := require.New(t)
		defer resetConfig()
		SetConfig(&Config{
			MinVersion:       tls.VersionTLS13,
			MaxVersion:       tls.VersionTLS13,
			CurvePreferences: []tls.CurveID{tls.CurveP384},
			CipherSuites:     []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384},
		})

		tlsConfig := NewTlsConfig()

		req.Equal(uint16(tls.VersionTLS13), tlsConfig.MinVersion)
		req.Equal(uint16(tls.VersionTLS13), tlsConfig.MaxVersion)
		req.Equal([]tls.CurveID{tls.CurveP384}, tlsConfig.CurvePreferences)
		req.Equal([]uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384}, tlsConfig.CipherSuites)
	})
}

// Test_Config_Validate checks the rules Config.Validate enforces. Validate asks the running build which curves
// and cipher suites it can offer, and a build in FIPS 140 mode offers fewer than a standard build. The subtests
// that name FIPS 140 mode run only under GODEBUG=fips140=on. They confirm that Validate rejects names that mode
// never allows and accepts the names it does allow. The subtest that expects every name Go lists to pass runs
// only on a standard build.
func Test_Config_Validate(t *testing.T) {
	t.Run("an unset config is valid", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{}

		err := cfg.Validate()

		req.NoError(err)
	})

	t.Run("a minimum above the maximum fails", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS12}

		err := cfg.Validate()

		req.ErrorContains(err, "minTLSVersion")
		req.ErrorContains(err, "maxTLSVersion")
	})

	t.Run("a minimum of TLS1.3 over an unset maximum is valid", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{MinVersion: tls.VersionTLS13}

		err := cfg.Validate()

		req.NoError(err)
	})

	t.Run("only post-quantum names under a range that includes TLS1.2 fails", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{CurvePreferences: []tls.CurveID{tls.X25519MLKEM768}}

		err := cfg.Validate()

		req.ErrorContains(err, "curvePreferences")
		req.ErrorContains(err, "TLS1.2")
	})

	t.Run("only post-quantum names under a range of TLS1.3 only is valid", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{MinVersion: tls.VersionTLS13, CurvePreferences: []tls.CurveID{tls.X25519MLKEM768}}

		err := cfg.Validate()

		req.NoError(err)
	})

	t.Run("only classical names under a range that includes TLS1.3 is valid", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{CurvePreferences: []tls.CurveID{tls.CurveP256, tls.CurveP384}}

		err := cfg.Validate()

		req.NoError(err)
	})

	t.Run("a curve the build does not offer fails", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{CurvePreferences: []tls.CurveID{tls.CurveID(65000), tls.X25519}}

		err := cfg.Validate()

		req.ErrorContains(err, "curvePreferences")
		req.ErrorContains(err, "is not supported by this build")
	})

	t.Run("a cipher suite the build does not offer fails", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{CipherSuites: []uint16{0xfafa}}

		err := cfg.Validate()

		req.ErrorContains(err, "cipherSuites")
		req.ErrorContains(err, "is not supported by this build")
	})

	t.Run("a cipher suite the build does not offer is ignored under a range of TLS1.3 only", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{MinVersion: tls.VersionTLS13, CipherSuites: []uint16{0xfafa}}

		err := cfg.Validate()

		req.NoError(err)
	})

	t.Run("a curve FIPS 140 mode never allows fails in that mode", func(t *testing.T) {
		if !fips140.Enabled() {
			t.Skip("FIPS 140 mode is off")
		}
		req := require.New(t)
		cfg := &Config{CurvePreferences: []tls.CurveID{tls.X25519}}

		err := cfg.Validate()

		req.ErrorContains(err, "curvePreferences")
		req.ErrorContains(err, "X25519")
		req.ErrorContains(err, "is not supported by this build")
	})

	t.Run("a ChaCha20 cipher suite fails in FIPS 140 mode", func(t *testing.T) {
		if !fips140.Enabled() {
			t.Skip("FIPS 140 mode is off")
		}
		req := require.New(t)
		cfg := &Config{CipherSuites: []uint16{tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256}}

		err := cfg.Validate()

		req.ErrorContains(err, "cipherSuites")
		req.ErrorContains(err, "TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256")
		req.ErrorContains(err, "is not supported by this build")
	})

	t.Run("a CBC cipher suite fails in FIPS 140 mode", func(t *testing.T) {
		if !fips140.Enabled() {
			t.Skip("FIPS 140 mode is off")
		}
		req := require.New(t)
		cfg := &Config{CipherSuites: []uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA}}

		err := cfg.Validate()

		req.ErrorContains(err, "cipherSuites")
		req.ErrorContains(err, "TLS_ECDHE_RSA_WITH_AES_128_CBC_SHA")
		req.ErrorContains(err, "is not supported by this build")
	})

	t.Run("the names FIPS 140 mode allows pass in that mode", func(t *testing.T) {
		if !fips140.Enabled() {
			t.Skip("FIPS 140 mode is off")
		}
		req := require.New(t)
		cfg := &Config{
			CurvePreferences: []tls.CurveID{tls.X25519MLKEM768, tls.CurveP256, tls.CurveP384},
			CipherSuites: []uint16{
				tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256,
				tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384,
				tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
				tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			},
		}

		err := cfg.Validate()

		req.NoError(err)
	})

	t.Run("every name Go lists passes on a standard build", func(t *testing.T) {
		if fips140.Enabled() {
			t.Skip("FIPS 140 mode is on")
		}
		req := require.New(t)
		src := map[interface{}]interface{}{
			"curvePreferences": []interface{}{"X25519MLKEM768", "X25519", "CurveP256", "CurveP384", "CurveP521"},
			"cipherSuites":     standardTls12SuiteNames(),
		}
		cfg, parseErr := ParseConfig(src)
		req.NoError(parseErr)

		err := cfg.Validate()

		req.NoError(err)
	})
}

func Test_Config_Section(t *testing.T) {
	t.Run("every set value is written under its key by name", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{
			MinVersion:       tls.VersionTLS12,
			MaxVersion:       tls.VersionTLS13,
			CurvePreferences: []tls.CurveID{tls.X25519MLKEM768, tls.CurveP256},
			CipherSuites:     []uint16{tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384},
		}
		expected := map[interface{}]interface{}{
			"minTLSVersion":    "TLS1.2",
			"maxTLSVersion":    "TLS1.3",
			"curvePreferences": []interface{}{"X25519MLKEM768", "CurveP256"},
			"cipherSuites":     []interface{}{"TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384"},
		}

		section := cfg.Section()

		req.Equal(expected, section)
	})

	t.Run("an unset config is an empty section", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{}

		section := cfg.Section()

		req.Equal(map[interface{}]interface{}{}, section)
	})

	t.Run("a section parses back to the same config", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{
			MinVersion:       tls.VersionTLS13,
			CurvePreferences: []tls.CurveID{tls.CurveP384},
			CipherSuites:     []uint16{tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256},
		}

		parsed, err := ParseConfigSection(cfg.Section())

		req.NoError(err)
		req.Equal(cfg, parsed)
	})
}

func Test_Config_Json(t *testing.T) {
	t.Run("a config marshals to its key names and value names", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{
			MinVersion:       tls.VersionTLS13,
			MaxVersion:       tls.VersionTLS13,
			CurvePreferences: []tls.CurveID{tls.X25519MLKEM768},
			CipherSuites:     []uint16{tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384},
		}
		expected := `{"minTLSVersion":"TLS1.3","maxTLSVersion":"TLS1.3","curvePreferences":["X25519MLKEM768"],"cipherSuites":["TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384"]}`

		data, err := json.Marshal(cfg)

		req.NoError(err)
		req.JSONEq(expected, string(data))
	})

	t.Run("an unset config marshals to an empty object", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{}

		data, err := json.Marshal(cfg)

		req.NoError(err)
		req.Equal("{}", string(data))
	})

	t.Run("JSON unmarshals to the same config", func(t *testing.T) {
		req := require.New(t)
		data := []byte(`{"minTLSVersion":"TLS1.2","curvePreferences":["CurveP256","CurveP384"]}`)
		expected := &Config{
			MinVersion:       tls.VersionTLS12,
			CurvePreferences: []tls.CurveID{tls.CurveP256, tls.CurveP384},
		}
		cfg := &Config{}

		err := json.Unmarshal(data, cfg)

		req.NoError(err)
		req.Equal(expected, cfg)
	})

	t.Run("an empty object unmarshals to an unset config", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{MinVersion: tls.VersionTLS13}

		err := json.Unmarshal([]byte(`{}`), cfg)

		req.NoError(err)
		req.Equal(&Config{}, cfg)
	})

	t.Run("an invalid name fails to unmarshal", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{}

		err := json.Unmarshal([]byte(`{"minTLSVersion":"TLS1.1"}`), cfg)

		req.ErrorContains(err, "TLS1.1")
	})

	t.Run("a value of the wrong type fails to unmarshal", func(t *testing.T) {
		req := require.New(t)
		cfg := &Config{}

		err := json.Unmarshal([]byte(`{"curvePreferences":"CurveP256"}`), cfg)

		req.ErrorContains(err, "curvePreferences")
	})
}

func standardTls12SuiteNames() []interface{} {
	var names []interface{}
	for _, suite := range tls.CipherSuites() {
		if suite.SupportedVersions[0] != tls.VersionTLS13 {
			names = append(names, suite.Name)
		}
	}
	return names
}
