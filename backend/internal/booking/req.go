package booking

import (
	"encoding/json"
	"errors"
)

type slotReqJSON struct {
	FieldID      string `json:"field_id"`
	Date         string `json:"date"`
	StartHour    *int   `json:"start_hour"`
	CustomerName string `json:"customer_name"`
	CustomerWA   string `json:"customer_wa"`
}

// ParseSlotReqJSON memvalidasi body booking dan mewajibkan start_hour dikirim.
func ParseSlotReqJSON(data []byte) (SlotReq, error) {
	var in slotReqJSON
	if err := json.Unmarshal(data, &in); err != nil {
		return SlotReq{}, err
	}
	if in.StartHour == nil {
		return SlotReq{}, errors.New("start_hour wajib diisi")
	}
	return SlotReq{
		FieldID:      in.FieldID,
		Date:         in.Date,
		StartHour:    *in.StartHour,
		CustomerName: in.CustomerName,
		CustomerWA:   in.CustomerWA,
	}, nil
}
