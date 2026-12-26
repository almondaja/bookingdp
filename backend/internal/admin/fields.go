package admin

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

type rateInput struct {
	DayType   string `json:"day_type"`
	StartHour int    `json:"start_hour"`
	EndHour   int    `json:"end_hour"`
	Price     int64  `json:"price"`
}

type fieldInput struct {
	Name  string      `json:"name"`
	Rates []rateInput `json:"rates"`
}

func (in fieldInput) validate() (string, error) {
	nama := strings.TrimSpace(in.Name)
	if nama == "" {
		return "", errors.New("nama lapangan wajib diisi")
	}
	seen := map[string]bool{}
	for i, rt := range in.Rates {
		if rt.DayType != "weekday" && rt.DayType != "weekend" {
			return "", fmt.Errorf("rate #%d: day_type harus weekday atau weekend", i+1)
		}
		if rt.StartHour < 0 || rt.StartHour > 23 {
			return "", fmt.Errorf("rate #%d: start_hour harus 0-23", i+1)
		}
		if rt.EndHour < 1 || rt.EndHour > 24 {
			return "", fmt.Errorf("rate #%d: end_hour harus 1-24", i+1)
		}
		if rt.EndHour <= rt.StartHour {
			return "", fmt.Errorf("rate #%d: end_hour harus lebih besar dari start_hour", i+1)
		}
		if rt.Price < 0 {
			return "", fmt.Errorf("rate #%d: price tidak boleh negatif", i+1)
		}
		key := fmt.Sprintf("%s-%d", rt.DayType, rt.StartHour)
		if seen[key] {
			return "", fmt.Errorf("rate #%d: duplikat %s jam %d", i+1, rt.DayType, rt.StartHour)
		}
		seen[key] = true
	}
	return nama, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
