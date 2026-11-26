package complaint

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strings"
	"time"

	"chuzhoe-mesto/backend/internal/cases"
	"chuzhoe-mesto/backend/internal/evidence"
)

type PhotoReader interface {
	Get(context.Context, string) ([]byte, error)
}

func title(reportType cases.ReportType) string {
	if reportType == cases.OrdinaryParking {
		return "Сообщение о предполагаемом нарушении правил остановки или стоянки"
	}
	return "Сообщение о предполагаемом нарушении правил парковки на месте для людей с инвалидностью"
}

type Photo struct {
	Kind       string    `json:"kind"`
	Filename   string    `json:"filename"`
	SHA256     string    `json:"sha256"`
	MIME       string    `json:"mime"`
	Size       int64     `json:"size_bytes"`
	UploadedAt time.Time `json:"uploaded_at"`
	ExpiresAt  time.Time `json:"-"`
	ObjectKey  string    `json:"-"`
}

func Missing(c cases.Case, photos []Photo) []string {
	missing := make([]string, 0, 6)
	if cases.NormalizePlate(c.PlateRaw) == "" {
		missing = append(missing, "Укажите госномер.")
	}
	if strings.TrimSpace(c.AddressRaw) == "" {
		missing = append(missing, "Укажите адрес наблюдения.")
	}
	if c.CapturedAt.IsZero() {
		missing = append(missing, "Укажите дату и время наблюдения.")
	}
	if c.ReportType == cases.OrdinaryParking && strings.TrimSpace(c.Narrative) == "" {
		missing = append(missing, "Опишите, что вы наблюдали.")
	}
	var wide, plate, rear bool
	for _, photo := range photos {
		wide = wide || photo.Kind == evidence.Wide
		plate = plate || photo.Kind == evidence.Plate
		rear = rear || photo.Kind == evidence.VehicleRear
	}
	if !plate {
		missing = append(missing, "Добавьте доступное фото госномера.")
	}
	if c.RearPhotoRequired() && !rear {
		missing = append(missing, "Добавьте доступное фото задней части автомобиля.")
	}
	if !wide {
		if c.ReportType == cases.OrdinaryParking {
			missing = append(missing, "Добавьте доступное фото общего плана, на котором видны автомобиль и его положение относительно дороги или парковочного места.")
		} else {
			missing = append(missing, "Добавьте доступное фото общего плана, на котором видны автомобиль и знак парковки для людей с инвалидностью.")
		}
	}
	return missing
}

func Text(c cases.Case, photos []Photo) string {
	var out strings.Builder
	out.WriteString("В подразделение Госавтоинспекции по месту события\n\n")
	out.WriteString(title(c.ReportType) + "\n\n")
	fmt.Fprintf(&out, "Дата и время наблюдения (UTC): %s\nАдрес: %s\nГосномер, указанный заявителем: %s\n",
		c.CapturedAt.UTC().Format(time.RFC3339), c.AddressRaw, c.PlateRaw)
	if c.Latitude != nil && c.Longitude != nil {
		fmt.Fprintf(&out, "Координаты, добавленные заявителем: %.6f, %.6f\n", *c.Latitude, *c.Longitude)
	}
	if notes := strings.TrimSpace(c.Narrative); notes != "" {
		fmt.Fprintf(&out, "\nОписание заявителя:\n%s\n", notes)
	}
	if c.ReportType == cases.OrdinaryParking {
		out.WriteString("\nПрошу проверить изложенные обстоятельства и оценить, соблюдались ли правила остановки или стоянки. ")
		out.WriteString("При наличии оснований прошу принять предусмотренные законом меры и сообщить о результатах рассмотрения.\n")
	} else {
		out.WriteString("\nПрошу проверить, находился ли автомобиль на месте, отведённом для остановки или стоянки транспортных средств людей с инвалидностью, и были ли нарушены правила его использования. ")
		out.WriteString("При наличии оснований прошу принять меры в соответствии с частью 2 статьи 12.19 КоАП РФ и сообщить о результатах рассмотрения.\n")
	}
	if len(photos) > 0 {
		out.WriteString("\nПриложения\n")
		for _, photo := range photos {
			switch photo.Kind {
			case evidence.Plate:
				fmt.Fprintf(&out, "- Крупный план госномера (%s).\n", photo.Filename)
			case evidence.VehicleRear:
				fmt.Fprintf(&out, "- Задняя часть автомобиля (%s).\n", photo.Filename)
			case evidence.Wide:
				if c.ReportType == cases.OrdinaryParking {
					fmt.Fprintf(&out, "- Общий план для проверки расположения автомобиля относительно дороги или парковочного места, знаков и разметки при их наличии (%s).\n", photo.Filename)
				} else {
					fmt.Fprintf(&out, "- Общий план для проверки расположения автомобиля относительно знака парковки для людей с инвалидностью и разметки при её наличии (%s).\n", photo.Filename)
				}
			}
		}
	}
	return out.String()
}

var ErrEvidenceUnavailable = errors.New("package evidence unavailable")

func ReadPhoto(ctx context.Context, store PhotoReader, photo Photo) ([]byte, error) {
	data, err := store.Get(ctx, photo.ObjectKey)
	if err != nil || int64(len(data)) != photo.Size || http.DetectContentType(data) != photo.MIME {
		return nil, ErrEvidenceUnavailable
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != photo.SHA256 {
		return nil, ErrEvidenceUnavailable
	}
	return data, nil
}

func PhotosUnexpired(photos []Photo) bool {
	now := time.Now()
	for _, photo := range photos {
		if !now.Before(photo.ExpiresAt) {
			return false
		}
	}
	return true
}

var complaintHTML = template.Must(template.New("complaint").Parse(`<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<style>body{margin:2rem auto;max-width:50rem;padding:0 1rem;font:1rem/1.6 system-ui,sans-serif}pre{white-space:pre-wrap;overflow-wrap:anywhere;font:inherit}</style>
</head>
<body><main><pre>{{.Text}}</pre></main></body>
</html>
`))

func BuildArchive(ctx context.Context, store PhotoReader, c cases.Case, photos []Photo) ([]byte, error) {
	var content bytes.Buffer
	archive := zip.NewWriter(&content)
	defer archive.Close()
	add := func(filename string, data []byte) error {
		// The input photos are compressed already. Store all entries without deflate.
		entry, err := archive.CreateHeader(&zip.FileHeader{Name: filename, Method: zip.Store})
		if err != nil {
			return err
		}
		_, err = entry.Write(data)
		return err
	}
	index, err := json.MarshalIndent(struct {
		ObservedAt time.Time `json:"observed_at"`
		Source     string    `json:"source"`
		Photos     []Photo   `json:"photos"`
	}{c.CapturedAt.UTC(), "Фотографии предоставлены заявителем", photos}, "", "  ")
	if err != nil {
		return nil, err
	}
	text := Text(c, photos)
	var html bytes.Buffer
	if err = complaintHTML.Execute(&html, struct{ Title, Text string }{title(c.ReportType), text}); err != nil {
		return nil, err
	}
	if err = add("complaint.html", html.Bytes()); err != nil {
		return nil, err
	}
	if err = add("complaint.txt", []byte(text)); err != nil {
		return nil, err
	}
	if err = add("evidence.json", index); err != nil {
		return nil, err
	}
	for _, photo := range photos {
		data, err := ReadPhoto(ctx, store, photo)
		if err != nil {
			return nil, err
		}
		if err = add(photo.Filename, data); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return content.Bytes(), nil
}
