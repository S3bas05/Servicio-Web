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

type Task struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Done        bool   `json:"done"`
}

type TaskInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Done        bool   `json:"done"`
}

var (
	tasks  []Task
	nextID = 1
	mutex  sync.RWMutex
)

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{
		"error": message,
	})
}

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

func getTasks(w http.ResponseWriter, r *http.Request) {
	mutex.RLock()

	result := make([]Task, len(tasks))
	copy(result, tasks)

	mutex.RUnlock()

	writeJSON(w, http.StatusOK, result)
}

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

func main() {

	router := mux.NewRouter()

	router.HandleFunc("/tasks", getTasks).Methods(http.MethodGet)
	router.HandleFunc("/tasks", createTask).Methods(http.MethodPost)

	router.HandleFunc("/tasks/{id:[0-9]+}", getTask).Methods(http.MethodGet)
	router.HandleFunc("/tasks/{id:[0-9]+}", updateTask).Methods(http.MethodPut)
	router.HandleFunc("/tasks/{id:[0-9]+}", deleteTask).Methods(http.MethodDelete)

	router.HandleFunc("/tasks/search", searchTasks).Methods(http.MethodGet)
	router.HandleFunc("/tasks/filter", filterTasks).Methods(http.MethodGet)

	server := &http.Server{
		Addr:              ":8080",
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Println("Servidor iniciado en http://localhost:8080")

	log.Fatal(server.ListenAndServe())
}
