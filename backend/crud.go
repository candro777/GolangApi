package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/gorilla/mux"
	_ "modernc.org/sqlite"
)

func enableCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Credentials", "true")

		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

type Company struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Address string `json:"address"`
}

var db *sql.DB

func initDB() error {
	var err error
	db, err = sql.Open("sqlite", "./companies.db")
	if err != nil {
		return err
	}

	err = db.Ping()
	if err != nil {
		return err
	}

	query := `
		CREATE TABLE IF NOT EXISTS companies (
			companies_id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			email TEXT,
			phone TEXT,
			address TEXT
		)`

	_, err = db.Exec(query)
	return err
}

func closeDB() {
	if db != nil {
		db.Close()
		fmt.Println("SQLite connection closed")
	}
}

func checkMixedCharacters(input string) bool {
	latinPattern := regexp.MustCompile(`[a-zA-Z]`)
	cyrillicPattern := regexp.MustCompile(`[а-яА-ЯёЁ]`)

	hasLatin := latinPattern.MatchString(input)
	hasCyrillic := cyrillicPattern.MatchString(input)

	return hasLatin && hasCyrillic
}

func CompaniesCreate(name, email, phone, address string) error {
	name = strings.TrimSpace(name)
	email = strings.TrimSpace(email)
	phone = strings.TrimSpace(phone)
	address = strings.TrimSpace(address)

	if name == "" || checkMixedCharacters(name) {
		return fmt.Errorf("некорректное имя")
	}

	query := `INSERT INTO companies (name, email, phone, address) VALUES (?, ?, ?, ?) RETURNING companies_id`

	var companyID int
	err := db.QueryRow(query, name, email, phone, address).Scan(&companyID)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return fmt.Errorf("значение уже существует в базе")
		}
		return fmt.Errorf("ошибка базы данных: %v", err)
	}

	fmt.Printf("Добавлена новая компания, id: %d, name: '%s', email: '%s', phone: '%s', address: '%s'\n",
		companyID, name, email, phone, address)
	return nil
}

func CompaniesRetrieveAll() ([]Company, error) {
	query := `SELECT companies_id, name, email, phone, address FROM companies ORDER BY companies_id ASC`

	rows, err := db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("ошибка при запросе: %v", err)
	}
	defer rows.Close()

	var companies []Company
	for rows.Next() {
		var c Company
		err := rows.Scan(&c.ID, &c.Name, &c.Email, &c.Phone, &c.Address)
		if err != nil {
			return nil, fmt.Errorf("ошибка при сканировании: %v", err)
		}
		companies = append(companies, c)
	}

	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("ошибка: %v", err)
	}

	return companies, nil
}

func CompaniesRetrieve(id int) (*Company, error) {
	query := `SELECT companies_id, name, email, phone, address FROM companies WHERE companies_id = ?`

	var company Company
	err := db.QueryRow(query, id).Scan(&company.ID, &company.Name, &company.Email, &company.Phone, &company.Address)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("нет значения в базе")
		}
		return nil, fmt.Errorf("ошибка базы данных: %v", err)
	}

	return &company, nil
}

func CompaniesUpdate(id int, newName, email, phone, address string) error {
	newName = strings.TrimSpace(newName)
	email = strings.TrimSpace(email)
	phone = strings.TrimSpace(phone)
	address = strings.TrimSpace(address)

	if newName == "" || checkMixedCharacters(newName) {
		return fmt.Errorf("некорректное имя")
	}

	queryUpdate := `UPDATE companies SET name = ?, email = ?, phone = ?, address = ? WHERE companies_id = ?`
	result, err := db.Exec(queryUpdate, newName, email, phone, address, id)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return fmt.Errorf("значение уже существует в базе")
		}
		return fmt.Errorf("ошибка базы данных: %v", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("компания с id %d не найдена", id)
	}

	return nil
}

func CompaniesDelete(id int) error {
	query := `DELETE FROM companies WHERE companies_id = ?`
	result, err := db.Exec(query, id)
	if err != nil {
		return fmt.Errorf("ошибка базы данных: %v", err)
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		return fmt.Errorf("компания с id %d не найдена", id)
	}

	return nil
}

func CompaniesDeleteMany(ids []string) ([]Company, error) {
	var deletedCompanies []Company

	for _, idStr := range ids {
		id, err := strconv.Atoi(idStr)
		if err != nil {
			continue
		}

		company, err := CompaniesRetrieve(id)
		if err != nil {
			continue
		}

		err = CompaniesDelete(id)
		if err != nil {
			continue
		}

		deletedCompanies = append(deletedCompanies, *company)
	}

	return deletedCompanies, nil
}

func CompaniesSearch(searchValues map[string]string, limit, offset int) ([]Company, error) {
	if len(searchValues) == 0 {
		return nil, nil
	}

	var conditions []string
	var values []interface{}

	for key, value := range searchValues {
		conditions = append(conditions, fmt.Sprintf("LOWER(%s) LIKE LOWER(?)", key))
		values = append(values, "%"+value+"%")
	}

	query := fmt.Sprintf(`
		SELECT companies_id, name, email, phone, address 
		FROM companies 
		WHERE %s 
		LIMIT ? OFFSET ?`,
		strings.Join(conditions, " AND "))

	values = append(values, limit, offset)

	rows, err := db.Query(query, values...)
	if err != nil {
		return nil, fmt.Errorf("ошибка при поиске: %v", err)
	}
	defer rows.Close()

	var results []Company
	for rows.Next() {
		var company Company
		err := rows.Scan(&company.ID, &company.Name, &company.Email, &company.Phone, &company.Address)
		if err != nil {
			return nil, fmt.Errorf("ошибка при сканировании: %v", err)
		}
		results = append(results, company)
	}

	return results, nil
}

func createCompanyHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Name    string `json:"name"`
		Email   string `json:"email"`
		Phone   string `json:"phone"`
		Address string `json:"address"`
	}

	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, `{"error": "Invalid JSON"}`, http.StatusBadRequest)
		return
	}

	if err := CompaniesCreate(request.Name, request.Email, request.Phone, request.Address); err != nil {
		http.Error(w, fmt.Sprintf(`{"error": "%s"}`, err.Error()), http.StatusBadRequest)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"message": "Company created successfully"})
}

func getAllCompaniesHandler(w http.ResponseWriter, r *http.Request) {
	companies, err := CompaniesRetrieveAll()
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error": "%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(companies)
}

func getCompanyHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, `{"error": "Invalid ID"}`, http.StatusBadRequest)
		return
	}

	company, err := CompaniesRetrieve(id)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error": "%s"}`, err.Error()), http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(company)
}

func updateCompanyHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, `{"error": "Invalid ID"}`, http.StatusBadRequest)
		return
	}

	var request struct {
		Name    string `json:"name"`
		Email   string `json:"email"`
		Phone   string `json:"phone"`
		Address string `json:"address"`
	}

	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, `{"error": "Invalid JSON"}`, http.StatusBadRequest)
		return
	}

	if err := CompaniesUpdate(id, request.Name, request.Email, request.Phone, request.Address); err != nil {
		http.Error(w, fmt.Sprintf(`{"error": "%s"}`, err.Error()), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Company updated successfully"})
}

func deleteCompanyHandler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	id, err := strconv.Atoi(vars["id"])
	if err != nil {
		http.Error(w, `{"error": "Invalid ID"}`, http.StatusBadRequest)
		return
	}

	if err := CompaniesDelete(id); err != nil {
		http.Error(w, fmt.Sprintf(`{"error": "%s"}`, err.Error()), http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"message": "Company deleted successfully"})
}

func deleteManyCompaniesHandler(w http.ResponseWriter, r *http.Request) {
	var request struct {
		IDs []string `json:"ids"`
	}

	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, `{"error": "Invalid JSON"}`, http.StatusBadRequest)
		return
	}

	deletedCompanies, err := CompaniesDeleteMany(request.IDs)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error": "%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Companies deleted successfully",
		"deleted": deletedCompanies,
	})
}

func searchCompaniesHandler(w http.ResponseWriter, r *http.Request) {
	queryParams := r.URL.Query()
	searchValues := make(map[string]string)

	if name := queryParams.Get("name"); name != "" {
		searchValues["name"] = name
	}
	if email := queryParams.Get("email"); email != "" {
		searchValues["email"] = email
	}
	if phone := queryParams.Get("phone"); phone != "" {
		searchValues["phone"] = phone
	}
	if address := queryParams.Get("address"); address != "" {
		searchValues["address"] = address
	}

	limit, _ := strconv.Atoi(queryParams.Get("limit"))
	if limit == 0 {
		limit = 10
	}

	offset, _ := strconv.Atoi(queryParams.Get("offset"))

	results, err := CompaniesSearch(searchValues, limit, offset)
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error": "%s"}`, err.Error()), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

func main() {

	err := initDB()
	if err != nil {
		log.Fatal("Error initializing database:", err)
	}
	defer closeDB()

	r := mux.NewRouter()

	r.HandleFunc("/companies", createCompanyHandler).Methods("POST")
	r.HandleFunc("/companies", getAllCompaniesHandler).Methods("GET")
	r.HandleFunc("/companies/{id}", getCompanyHandler).Methods("GET")
	r.HandleFunc("/companies/{id}", updateCompanyHandler).Methods("PUT")
	r.HandleFunc("/companies/{id}", deleteCompanyHandler).Methods("DELETE")
	r.HandleFunc("/companies", deleteManyCompaniesHandler).Methods("DELETE")
	r.HandleFunc("/companies/search", searchCompaniesHandler).Methods("GET")

	corsRouter := enableCORS(r)

	fmt.Println("Server starting on :8080")
	log.Fatal(http.ListenAndServe(":8080", corsRouter))
}
