package gtk4app

import (
	"errors"
	"fmt"
	"log"
	"strings"

	"gpet/internal/petpack"
	gpetruntime "gpet/internal/runtime"
	"gpet/internal/settings"
)

func loadRuntimeApp() (*RuntimeApp, error) {
	settingsPath, err := settings.DefaultPath()
	if err != nil {
		log.Printf("settings path unavailable, using in-memory defaults: %v", err)
	}

	appSettings, err := settings.Load(settingsPath)
	if err != nil {
		log.Printf("settings load warning: %v", err)
	}
	if settingsPath != "" {
		if saveErr := settings.Save(settingsPath, appSettings); saveErr != nil {
			log.Printf("settings save warning: %v", saveErr)
		}
	}

	pack, err := loadConfiguredPetPack(appSettings.PetPackPath)
	if err != nil {
		log.Printf("pet pack load warning: %v", err)
	}

	rt := gpetruntime.New()
	return NewRuntimeApp(settingsPath, appSettings, pack, rt), nil
}

func loadConfiguredPetPack(path string) (*petpack.Pack, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return petpack.LoadDefault()
	}
	pack, err := petpack.Load(path)
	if err == nil {
		return pack, nil
	}

	defaultPack, defaultErr := petpack.LoadDefault()
	if defaultErr != nil {
		return nil, errors.Join(err, defaultErr)
	}
	return defaultPack, fmt.Errorf("load selected pet pack: %w", err)
}
