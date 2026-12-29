package config

import (
	"fmt"
	"os"
)

// GeoIPProvider is a configuration option to select the GeoIP lookup provider.
type GeoIPProvider string

const (
	// GeoIPDummyProvider always returns the XX country code.
	GeoIPDummyProvider GeoIPProvider = "dummy"
	// GeoIPMaxMindProvider looks up IP addresses via the MaxMind GeoIP database.
	GeoIPMaxMindProvider GeoIPProvider = "maxmind"
	// GeoIPIP2LocationProvider looks up IP addresses via an IP2Location MMDB database, such as IP2Location LITE DB1.
	GeoIPIP2LocationProvider GeoIPProvider = "ip2location"
)

func (p GeoIPProvider) Validate() error {
	switch p {
	case GeoIPDummyProvider:
	case GeoIPMaxMindProvider:
	case GeoIPIP2LocationProvider:
	default:
		return fmt.Errorf("invalid GeoIP provider: %s", p)
	}
	return nil
}

// GeoIPConfig is the structure configuring the GeoIP lookup process.
type GeoIPConfig struct {
	Provider   GeoIPProvider `yaml:"provider" json:"provider" default:"dummy"`
	GeoIP2File string        `yaml:"maxmind-geoip2-file" json:"maxmind-geoip2-file" default:"/var/lib/GeoIP/GeoIP2-Country.mmdb"`
	// IP2LocationFile is the path to an IP2Location MMDB database in the GeoLite2 Country layout.
	IP2LocationFile string `yaml:"ip2location-file" json:"ip2location-file" default:"/var/lib/GeoIP/IP2LOCATION-LITE-DB1.MMDB"`
}

// Validate checks the configuration.
func (config GeoIPConfig) Validate() error {
	if err := config.Provider.Validate(); err != nil {
		return wrap(err, "provider")
	}
	if config.Provider == GeoIPMaxMindProvider {
		stat, err := os.Stat(config.GeoIP2File)
		if err != nil {
			return wrapWithMessage(err, "maxmind-geoip2-file", "invalid MaxMind GeoIP2 file: %s", config.GeoIP2File)
		}
		if stat.IsDir() {
			return fmt.Errorf("invalid MaxMind GeoIP2 file: %s (is a directory)", config.GeoIP2File)
		}
	}
	if config.Provider == GeoIPIP2LocationProvider {
		stat, err := os.Stat(config.IP2LocationFile)
		if err != nil {
			return wrapWithMessage(err, "ip2location-file", "invalid IP2Location file: %s", config.IP2LocationFile)
		}
		if stat.IsDir() {
			return fmt.Errorf("invalid IP2Location file: %s (is a directory)", config.IP2LocationFile)
		}
	}
	return nil
}
