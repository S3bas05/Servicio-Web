package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/mux"
)

// Task representa una tarea.
type Task struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Done        bool   `json:"done"`
}

// TaskInput representa los datos recibidos del usuario.
type TaskInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Done        bool   `json:"done"`
}

// Almacenamiento temporal de las tareas.
var (
	tasks  []Task
	nextID = 1
	mutex  sync.RWMutex
)

// writeJSON devuelve respuestas en formato JSON.
func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

// writeError devuelve mensajes de error.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{
		"error": message,
	})
}

// decodeJSON lee y valida el JSON recibido.
func decodeJSON(r *http.Request, destination interface{}) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		return err
	}

	var extra interface{}

	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("el cuerpo debe contener un solo objeto JSON")
	}

	return nil
}

// GET: obtener todas las tareas.
func getTasks(w http.ResponseWriter, r *http.Request) {
	mutex.RLock()

	result := make([]Task, len(tasks))
	copy(result, tasks)

	mutex.RUnlock()

	writeJSON(w, http.StatusOK, result)
}

// POST: crear una tarea.
func createTask(w http.ResponseWriter, r *http.Request) {
	var input TaskInput

	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "JSON inválido: "+err.Error())
		return
	}

	input.Title = strings.TrimSpace(input.Title)

	if input.Title == "" {
		writeError(w, http.StatusBadRequest, "El título es obligatorio")
		return
	}

	mutex.Lock()

	task := Task{
		ID:          nextID,
		Title:       input.Title,
		Description: input.Description,
		Done:        input.Done,
	}

	tasks = append(tasks, task)
	nextID++

	mutex.Unlock()

	w.Header().Set("Location", "/tasks/"+strconv.Itoa(task.ID))

	writeJSON(w, http.StatusCreated, task)
}

// GET: obtener una tarea por su ID.
func getTask(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	id, err := strconv.Atoi(vars["id"])

	if err != nil {
		writeError(w, http.StatusBadRequest, "ID inválido")
		return
	}

	mutex.RLock()

	var found *Task

	for i := range tasks {
		if tasks[i].ID == id {
			taskCopy := tasks[i]
			found = &taskCopy
			break
		}
	}

	mutex.RUnlock()

	if found == nil {
		writeError(w, http.StatusNotFound, "Tarea no encontrada")
		return
	}

	writeJSON(w, http.StatusOK, found)
}

// PUT: actualizar una tarea por su ID.
func updateTask(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	id, err := strconv.Atoi(vars["id"])

	if err != nil {
		writeError(w, http.StatusBadRequest, "ID inválido")
		return
	}

	var input TaskInput

	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "JSON inválido: "+err.Error())
		return
	}

	input.Title = strings.TrimSpace(input.Title)

	if input.Title == "" {
		writeError(w, http.StatusBadRequest, "El título es obligatorio")
		return
	}

	mutex.Lock()
	defer mutex.Unlock()

	for i := range tasks {
		if tasks[i].ID == id {
			tasks[i].Title = input.Title
			tasks[i].Description = input.Description
			tasks[i].Done = input.Done

			writeJSON(w, http.StatusOK, tasks[i])
			return
		}
	}

	writeError(w, http.StatusNotFound, "Tarea no encontrada")
}

// DELETE: eliminar una tarea por su ID.
func deleteTask(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)

	id, err := strconv.Atoi(vars["id"])

	if err != nil {
		writeError(w, http.StatusBadRequest, "ID inválido")
		return
	}

	mutex.Lock()
	defer mutex.Unlock()

	for i := range tasks {
		if tasks[i].ID == id {
			tasks = append(tasks[:i], tasks[i+1:]...)

			w.WriteHeader(http.StatusNoContent)
			return
		}
	}

	writeError(w, http.StatusNotFound, "Tarea no encontrada")
}

// GET: buscar tareas por título.
func searchTasks(w http.ResponseWriter, r *http.Request) {
	title := strings.TrimSpace(r.URL.Query().Get("title"))

	if title == "" {
		writeError(w, http.StatusBadRequest, "Debes proporcionar el parámetro title")
		return
	}

	mutex.RLock()

	var results []Task

	for _, task := range tasks {
		if strings.Contains(
			strings.ToLower(task.Title),
			strings.ToLower(title),
		) {
			results = append(results, task)
		}
	}

	mutex.RUnlock()

	if results == nil {
		results = []Task{}
	}

	writeJSON(w, http.StatusOK, results)
}

// GET: filtrar tareas por estado.
func filterTasks(w http.ResponseWriter, r *http.Request) {
	doneParam := r.URL.Query().Get("done")

	done, err := strconv.ParseBool(doneParam)

	if err != nil {
		writeError(w, http.StatusBadRequest, "El parámetro done debe ser true o false")
		return
	}

	mutex.RLock()

	var results []Task

	for _, task := range tasks {
		if task.Done == done {
			results = append(results, task)
		}
	}

	mutex.RUnlock()

	if results == nil {
		results = []Task{}
	}

	writeJSON(w, http.StatusOK, results)
}

// Función principal.
func main() {

	// Crear el enrutador.
	router := mux.NewRouter()

	// Rutas CRUD.
	router.HandleFunc("/tasks", getTasks).Methods(http.MethodGet)
	router.HandleFunc("/tasks", createTask).Methods(http.MethodPost)

	router.HandleFunc("/tasks/{id:[0-9]+}", getTask).Methods(http.MethodGet)
	router.HandleFunc("/tasks/{id:[0-9]+}", updateTask).Methods(http.MethodPut)
	router.HandleFunc("/tasks/{id:[0-9]+}", deleteTask).Methods(http.MethodDelete)

	// Rutas adicionales.
	router.HandleFunc("/tasks/search", searchTasks).Methods(http.MethodGet)
	router.HandleFunc("/tasks/filter", filterTasks).Methods(http.MethodGet)

	// Configuración del servidor.
	server := &http.Server{
		Addr:              ":8080",
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Println("Servidor iniciado en http://localhost:8080")

	log.Fatal(server.ListenAndServe())
}
