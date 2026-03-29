package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gen2brain/go-fitz"
)

func convertHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	err := r.ParseMultipartForm(32 << 20)
	if err != nil {
		http.Error(w, "failed to parse form", http.StatusBadRequest)
		return
	}

	file, _, err := r.FormFile("pdf")
	if err != nil {
		http.Error(w, "pdf file is required", http.StatusBadRequest)
		return
	}
	defer file.Close()

	buf := bytes.NewBuffer(nil)
	if _, err := io.Copy(buf, file); err != nil {
		http.Error(w, "failed to read pdf", http.StatusInternalServerError)
		return
	}

	doc, err := fitz.NewFromReader(buf)
	if err != nil {
		http.Error(w, "failed to open pdf", http.StatusInternalServerError)
		return
	}
	defer doc.Close()

	pagesStr := r.FormValue("pages")
	if pagesStr == "" {
		pagesStr = "0"
	}
	pageIndexes := parsePages(pagesStr)
	if len(pageIndexes) == 0 {
		http.Error(w, "invalid pages parameter", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	results := make(map[string]string)

	for _, idx := range pageIndexes {
		if idx < 0 || idx >= doc.NumPage() {
			results[fmt.Sprintf("page_%d", idx)] = "page out of range"
			continue
		}
		img, err := doc.Image(idx)
		if err != nil {
			results[fmt.Sprintf("page_%d", idx)] = "error converting page"
			continue
		}

		var imgBuf bytes.Buffer
		if err := png.Encode(&imgBuf, img); err != nil {
			results[fmt.Sprintf("page_%d", idx)] = "error encoding image"
			continue
		}

		results[fmt.Sprintf("page_%d", idx)] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(imgBuf.Bytes())
	}

	json.NewEncoder(w).Encode(results)
}

func parsePages(pages string) []int {
	var result []int
	parts := strings.Split(pages, ",")
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if strings.Contains(p, "-") {
			rangeParts := strings.Split(p, "-")
			if len(rangeParts) != 2 {
				continue
			}
			start, err1 := strconv.Atoi(rangeParts[0])
			end, err2 := strconv.Atoi(rangeParts[1])
			if err1 != nil || err2 != nil || start > end {
				continue
			}
			for i := start; i <= end; i++ {
				result = append(result, i-1)
			}
		} else {
			num, err := strconv.Atoi(p)
			if err == nil {
				result = append(result, num-1)
			}
		}
	}
	return result
}

func main() {
	http.HandleFunc("/convert", convertHandler)
	log.Println("Server running on :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}
