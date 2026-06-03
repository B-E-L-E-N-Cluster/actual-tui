// Package client provides a Go wrapper around the official @actual-app/cli binary.
// It shells out to the `actual` command, captures JSON output, and unmarshals it
// into typed structs. Authentication credentials are passed only via child-process
// environment variables — they are never written to logs or command arguments.
package client

// Account represents an Actual Budget account.
// Shape verified from live `accounts list` output.
type Account struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	OffBudget bool   `json:"offbudget"`
	Closed    bool   `json:"closed"`
	Balance   int64  `json:"balance"`
}

// Transaction represents an Actual Budget transaction.
// Money amounts are in minor units (cents / smallest currency unit).
// Payee and Category hold IDs; resolve them to names via the payee/category
// lookup maps on the ui (built by Categories/Payees API calls).
type Transaction struct {
	ID       string `json:"id,omitempty"`
	Account  string `json:"account"`
	Date     string `json:"date"`
	Amount   int64  `json:"amount"`
	Payee    string `json:"payee,omitempty"`
	Category string `json:"category,omitempty"`
	Notes    string `json:"notes,omitempty"`
	Cleared  bool   `json:"cleared,omitempty"`
}

// Category represents an Actual Budget spending category.
type Category struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	GroupID  string `json:"group_id"`
	IsIncome bool   `json:"is_income"`
}

// Payee represents an Actual Budget payee.
type Payee struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// BudgetCategory is a single category row within a budget month.
// Money amounts are in minor units.
type BudgetCategory struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Budgeted int64  `json:"budgeted"`
	Spent    int64  `json:"spent"`
	Balance  int64  `json:"balance"`
}

// BudgetCategoryGroup is a group of BudgetCategory entries within a budget month.
type BudgetCategoryGroup struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Categories []BudgetCategory `json:"categories"`
}

// BudgetMonth holds the budget data for a single YYYY-MM month.
type BudgetMonth struct {
	Month          string                `json:"month"`
	CategoryGroups []BudgetCategoryGroup `json:"categoryGroups"`
}

// Schedule represents an Actual Budget schedule (a recurring/upcoming planned
// transaction). The exact CLI output shape is NOT verified against a live server
// (the official `schedules list` may return [] when none exist), so all fields
// are optional and tolerate absence — they unmarshal to zero values rather than
// erroring, mirroring the defensive-parsing approach used elsewhere.
type Schedule struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	Account   string `json:"account,omitempty"`
	Payee     string `json:"payee,omitempty"`
	Amount    int64  `json:"amount,omitempty"`
	NextDate  string `json:"next_date,omitempty"`
	Completed bool   `json:"completed,omitempty"`
}
