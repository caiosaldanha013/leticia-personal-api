package app

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const maxUploadSize = 12 << 20

var filenameCleaner = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w)
		return
	}

	relative := strings.TrimPrefix(r.URL.Path, "/media/")
	path, ok := resolveMediaPath(relative)
	if !ok {
		writeErrorMessage(w, http.StatusNotFound, "arquivo nao encontrado")
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, path)
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}

	area := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/uploads/"), "/")
	dirName, ok := uploadDir(area)
	if !ok {
		writeErrorMessage(w, http.StatusBadRequest, "area de upload invalida")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)
	if err := r.ParseMultipartForm(maxUploadSize); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeErrorMessage(w, http.StatusBadRequest, "campo multipart 'file' e obrigatorio")
		return
	}
	defer file.Close()

	dir := mediaWriteDir(dirName)
	if err := os.MkdirAll(dir, 0755); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !allowedImageExtension(ext) {
		writeErrorMessage(w, http.StatusBadRequest, "tipo de imagem nao permitido")
		return
	}

	name := safeBaseName(strings.TrimSuffix(header.Filename, ext))
	if name == "" {
		name = "imagem"
	}
	filename := fmt.Sprintf("%s_%d%s", name, time.Now().UnixNano(), ext)
	fullPath := filepath.Join(dir, filename)

	dst, err := os.Create(fullPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	relative := filepath.ToSlash(filepath.Join(dirName, filename))
	writeJSON(w, http.StatusCreated, map[string]string{
		"path": relative,
		"url":  "/media/" + relative,
	})
}

func mediaWriteDir(dirName string) string {
	if env := strings.TrimSpace(os.Getenv("MEDIA_ROOT")); env != "" {
		return filepath.Join(env, dirName)
	}
	for _, root := range mediaRoots() {
		if info, err := os.Stat(filepath.Join(root, dirName)); err == nil && info.IsDir() {
			return filepath.Join(root, dirName)
		}
	}
	return dirName
}

func uploadDir(area string) (string, bool) {
	switch area {
	case "exercicios", "treinos", "img_treinos":
		return "img_treinos", true
	case "avaliacoes", "img_avaliacoes":
		return "img_avaliacoes", true
	default:
		return "", false
	}
}

func allowedImageExtension(ext string) bool {
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp":
		return true
	default:
		return false
	}
}

func safeBaseName(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	value = strings.ReplaceAll(value, " ", "_")
	value = filenameCleaner.ReplaceAllString(value, "_")
	value = strings.Trim(value, "._-")
	if len(value) > 80 {
		value = value[:80]
	}
	return value
}

func resolveMediaPath(relative string) (string, bool) {
	relative = filepath.Clean(filepath.FromSlash(strings.TrimPrefix(relative, "/")))
	if relative == "." || strings.HasPrefix(relative, "..") {
		return "", false
	}

	for _, root := range mediaRoots() {
		candidate := filepath.Join(root, relative)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate, true
		}
		if found, ok := resolveCaseInsensitive(root, relative); ok {
			return found, true
		}
	}

	return "", false
}

func mediaRoots() []string {
	roots := []string{}
	if env := strings.TrimSpace(os.Getenv("MEDIA_ROOT")); env != "" {
		for _, root := range filepath.SplitList(env) {
			if root = strings.TrimSpace(root); root != "" {
				roots = append(roots, root)
			}
		}
	}
	roots = append(roots, ".", "..", "../..")
	return roots
}

func resolveCaseInsensitive(root string, relative string) (string, bool) {
	parts := strings.Split(relative, string(filepath.Separator))
	current := root

	for _, part := range parts {
		entries, err := os.ReadDir(current)
		if err != nil {
			return "", false
		}
		found := ""
		for _, entry := range entries {
			if strings.EqualFold(entry.Name(), part) {
				found = entry.Name()
				break
			}
		}
		if found == "" {
			return "", false
		}
		current = filepath.Join(current, found)
	}

	if info, err := os.Stat(current); err == nil && !info.IsDir() {
		return current, true
	}
	return "", false
}

func contentTypeFor(path string) string {
	if ctype := mime.TypeByExtension(strings.ToLower(filepath.Ext(path))); ctype != "" {
		return ctype
	}
	return "application/octet-stream"
}
