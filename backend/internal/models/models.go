package models

import (
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"time"
)

type Transaction struct {
	ID                 string    `json:"id"`
	Sender             string    `json:"sender"`
	Receiver           string    `json:"receiver"`
	Amount             int64     `json:"amount_minor"`
	Currency           string    `json:"currency"`
	Timestamp          time.Time `json:"timestamp"`
	Type               string    `json:"type"`
	SourceCountry      string    `json:"source_country"`
	DestinationCountry string    `json:"destination_country"`
	DeviceID           string    `json:"device_id"`
	Status             string    `json:"status"`
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
var countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)
var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

func ValidID(id string) bool { return idPattern.MatchString(id) }

func (t Transaction) Validate() error {
	if !ValidID(t.ID) || !ValidID(t.Sender) || !ValidID(t.Receiver) || !ValidID(t.DeviceID) || t.Sender == t.Receiver {
		return errors.New("invalid transaction, account or device identifier")
	}
	if t.Amount <= 0 || t.Amount > 1_000_000_000_000 || !currencyPattern.MatchString(t.Currency) {
		return errors.New("invalid amount or currency")
	}
	if t.Timestamp.Year() < 2000 || t.Timestamp.After(time.Now().Add(5*time.Minute)) {
		return errors.New("timestamp outside accepted range")
	}
	if !countryPattern.MatchString(t.SourceCountry) || !countryPattern.MatchString(t.DestinationCountry) {
		return errors.New("countries must use two uppercase letters")
	}
	switch t.Type {
	case "transfer", "payment", "payout", "refund":
	default:
		return errors.New("unsupported transaction type")
	}
	switch t.Status {
	case "settled", "pending", "failed":
	default:
		return errors.New("unsupported transaction status")
	}
	return nil
}

func Decode(r io.Reader, target any) error {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return err
	}
	if err := d.Decode(new(json.RawMessage)); err != io.EOF {
		return errors.New("expected one JSON value")
	}
	return nil
}
