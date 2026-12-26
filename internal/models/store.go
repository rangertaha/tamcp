package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Record is a saved model in the database.
type Record struct {
	Name      string `gorm:"primaryKey;size:64"`
	Data      []byte `gorm:"not null"`
	UpdatedAt time.Time
}

// TableName of the saved models.
func (Record) TableName() string { return "models" }

// Store keeps models in the database.
type Store struct{ db *gorm.DB }

// NewStore makes the table when it isn't there.
func NewStore(db *gorm.DB) (*Store, error) {
	if err := db.AutoMigrate(&Record{}); err != nil {
		return nil, fmt.Errorf("migrate models: %w", err)
	}
	return &Store{db}, nil
}

// Exists is true for the name of a saved model.
func (s *Store) Exists(name string) bool {
	var n int64
	return s.db.Model(&Record{}).Where("name = ?", name).Count(&n).Error == nil && n > 0
}

// Save writes a model. One with the same name is only replaced with replace.
func (s *Store) Save(m *Model, replace bool) error {
	data, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("save model %s: %w", m.Name, err)
	}
	db := s.db.Clauses(clause.OnConflict{DoNothing: true})
	if replace {
		db = s.db.Clauses(clause.OnConflict{UpdateAll: true})
	}
	res := db.Create(&Record{Name: m.Name, Data: data})
	if res.Error != nil {
		return fmt.Errorf("save model %s: %w", m.Name, res.Error)
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("there is a model %s already, use another name or replace", m.Name)
	}
	return nil
}

// List returns all models by name.
func (s *Store) List() ([]*Model, error) {
	var list []Record
	if err := s.db.Order("name").Find(&list).Error; err != nil {
		return nil, fmt.Errorf("list models: %w", err)
	}
	out := make([]*Model, len(list))
	for i, r := range list {
		if err := json.Unmarshal(r.Data, &out[i]); err != nil {
			return nil, fmt.Errorf("model %s is damaged: %w", r.Name, err)
		}
	}
	return out, nil
}

// Load reads a model.
func (s *Store) Load(name string) (*Model, error) {
	var r Record
	err := s.db.Where("name = ?", name).Take(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, s.missing(name)
	}
	if err != nil {
		return nil, fmt.Errorf("load model %s: %w", name, err)
	}
	m := &Model{}
	if err := json.Unmarshal(r.Data, m); err != nil {
		return nil, fmt.Errorf("model %s is damaged: %w", name, err)
	}
	return m, nil
}

// Delete removes a model.
func (s *Store) Delete(name string) error {
	res := s.db.Where("name = ?", name).Delete(&Record{})
	if res.Error != nil {
		return fmt.Errorf("delete model %s: %w", name, res.Error)
	}
	if res.RowsAffected == 0 {
		return s.missing(name)
	}
	return nil
}

func (s *Store) missing(name string) error {
	var names []string
	if err := s.db.Model(&Record{}).Order("name").Pluck("name", &names).Error; err != nil {
		return fmt.Errorf("list models: %w", err)
	}
	if len(names) == 0 {
		return fmt.Errorf("there is no model %q, none are saved yet", name)
	}
	return fmt.Errorf("there is no model %q, the saved ones are %s", name, strings.Join(names, ", "))
}
