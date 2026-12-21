package store

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// settingRow is one setting, as the file holds it.
type settingRow struct {
	Key   string `gorm:"primaryKey;size:64"`
	Value string `gorm:"type:text;not null"`
}

// TableName is the settings table's name.
func (settingRow) TableName() string { return "settings" }

// metaRow is one piece of the app's own bookkeeping, as the file holds
// it: the schema's version, the app's version, and the like.
type metaRow struct {
	Key   string `gorm:"primaryKey;size:64"`
	Value string `gorm:"type:text;not null"`
}

// TableName is the app_meta table's name.
func (metaRow) TableName() string { return "app_meta" }

// GetSetting reads a setting, and whether it was there.
func (s *Store) GetSetting(key string) (string, bool, error) {
	var row settingRow
	err := s.db.Where("key = ?", key).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("store: reading setting %q: %w", key, err)
	}
	return row.Value, true, nil
}

// SetSetting writes a setting, replacing what was there.
func (s *Store) SetSetting(key, value string) error {
	row := settingRow{Key: key, Value: value}
	if err := s.db.Save(&row).Error; err != nil {
		return fmt.Errorf("store: writing setting %q: %w", key, err)
	}
	return nil
}

// GetMeta reads a piece of the app's bookkeeping, and whether it was
// there.
func (s *Store) GetMeta(key string) (string, bool, error) {
	var row metaRow
	err := s.db.Where("key = ?", key).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", false, nil
	}
	if err != nil {
		if IsMissingTable(err) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("store: reading %q: %w", key, err)
	}
	return row.Value, true, nil
}

// SetMeta writes a piece of the app's bookkeeping, replacing what was
// there.
func (s *Store) SetMeta(key, value string) error {
	row := metaRow{Key: key, Value: value}
	if err := s.db.Save(&row).Error; err != nil {
		return fmt.Errorf("store: writing %q: %w", key, err)
	}
	return nil
}
