package config

import (
	"fmt"
	"time"
)

type Backup struct {
	Format    string            `json:"format"`
	Version   int               `json:"version"`
	Created   string            `json:"created"`
	Settings  Settings          `json:"settings"`
	Outbounds []Outbound        `json:"outbounds"`
	Fallbacks []Fallback        `json:"fallbacks"`
	Routes    []Route           `json:"routes"`
	Inbounds  []Inbound         `json:"inbounds"`
	Statics   []Static          `json:"statics"`
	Files     map[string]string `json:"files,omitempty"`
	Legacy
}

const BackupFormat = "proximity-backup"

func (config *Config) Export(created time.Time) Backup {
	clone := config.Clone()
	return Backup{Format: BackupFormat, Version: clone.Version,
		Created: created.UTC().Format(time.RFC3339), Settings: clone.Settings,
		Outbounds: clone.Outbounds, Fallbacks: clone.Fallbacks, Routes: clone.Routes,
		Inbounds: clone.Inbounds, Statics: clone.Statics}
}

func (config *Config) Import(backup Backup, settings bool) error {
	if backup.Format != BackupFormat {
		return fmt.Errorf("unexpected backup format '%v'", backup.Format)
	} else if backup.Version < 1 || backup.Version > currentVersion {
		return fmt.Errorf("unexpected backup version (%v)", backup.Version)
	}
	source := Config{Version: backup.Version, Settings: backup.Settings,
		Outbounds: backup.Outbounds, Fallbacks: backup.Fallbacks, Routes: backup.Routes,
		Inbounds: backup.Inbounds, Statics: backup.Statics, Legacy: backup.Legacy}
	source.adopt()
	source = source.Clone()
	for index := range source.Routes {
		if source.Routes[index].Key != "" {
			continue
		} else if key, err := makeKey(); err != nil {
			return err
		} else {
			source.Routes[index].Key = key
		}
	}
	if err := source.migrate(); err != nil {
		return err
	} else if !settings {
		target := source.Settings.DefaultTarget
		source.Settings = config.Settings
		source.Settings.DefaultTarget = target
	}
	if source.Outbounds == nil {
		source.Outbounds = []Outbound{}
	}
	if source.Fallbacks == nil {
		source.Fallbacks = []Fallback{}
	}
	if source.Routes == nil {
		source.Routes = []Route{}
	}
	config.Settings, config.Outbounds = source.Settings, source.Outbounds
	config.Fallbacks, config.Routes = source.Fallbacks, source.Routes
	if backup.Version >= inboundVersion {
		config.Inbounds = source.Inbounds
	}
	config.Statics = source.Statics
	return nil
}

func (config *Config) Reset() {
	users, secret := config.Users, config.Secret
	*config = Default()
	config.Users, config.Secret = users, secret
}
