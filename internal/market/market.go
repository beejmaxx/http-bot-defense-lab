package market

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

var (
	ErrInvalidOrder      = errors.New("invalid order")
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrOrderNotFound     = errors.New("order not found")
	ErrOrderNotOwned     = errors.New("order not owned by account")
)

type Item struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	BuyPrice  int64  `json:"buy_price"`
	SellPrice int64  `json:"sell_price"`
}

type Order struct {
	ID        string    `json:"id"`
	AccountID string    `json:"account_id"`
	ItemID    string    `json:"item_id"`
	Side      string    `json:"side"`
	Price     int64     `json:"price"`
	Quantity  int       `json:"quantity"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Account struct {
	ID      string `json:"id"`
	Balance int64  `json:"balance"`
}

type Service struct {
	mu       sync.RWMutex
	items    map[string]Item
	accounts map[string]*Account
	orders   map[string]*Order
	nextID   uint64
}

func New() *Service {
	items := []Item{
		{ID: "item-curveball", Name: "Curveball Card", BuyPrice: 120, SellPrice: 135},
		{ID: "item-diamond", Name: "Diamond Glove", BuyPrice: 850, SellPrice: 910},
		{ID: "item-stadium", Name: "Harbor Stadium", BuyPrice: 430, SellPrice: 470},
		{ID: "item-sponsor", Name: "Synthetic Sponsor", BuyPrice: 210, SellPrice: 245},
	}
	indexed := make(map[string]Item, len(items))
	for _, item := range items {
		indexed[item.ID] = item
	}
	return &Service{
		items:    indexed,
		accounts: make(map[string]*Account),
		orders:   make(map[string]*Order),
	}
}

func (s *Service) Items() []Item {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Item, 0, len(s.items))
	for _, item := range s.items {
		result = append(result, item)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func (s *Service) HasItem(itemID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.items[itemID]
	return ok
}

func (s *Service) Account(accountID string) Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	account := s.ensureAccount(accountID)
	return *account
}

func (s *Service) CreateOrder(accountID, itemID, side string, price int64, quantity int, at time.Time) (Order, error) {
	if accountID == "" || price <= 0 || quantity <= 0 || (side != "buy" && side != "sell") {
		return Order{}, ErrInvalidOrder
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[itemID]; !ok {
		return Order{}, fmt.Errorf("%w: unknown item", ErrInvalidOrder)
	}
	account := s.ensureAccount(accountID)
	if side == "buy" {
		cost := price * int64(quantity)
		if account.Balance < cost {
			return Order{}, ErrInsufficientFunds
		}
		account.Balance -= cost
	}
	s.nextID++
	order := &Order{
		ID:        fmt.Sprintf("order-%08d", s.nextID),
		AccountID: accountID,
		ItemID:    itemID,
		Side:      side,
		Price:     price,
		Quantity:  quantity,
		Status:    "open",
		CreatedAt: at.UTC(),
		UpdatedAt: at.UTC(),
	}
	s.orders[order.ID] = order
	return *order, nil
}

func (s *Service) CancelOrder(accountID, orderID string, at time.Time) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	order := s.orders[orderID]
	if order == nil {
		return Order{}, ErrOrderNotFound
	}
	if order.AccountID != accountID {
		return Order{}, ErrOrderNotOwned
	}
	if order.Status != "open" {
		return *order, nil
	}
	order.Status = "cancelled"
	order.UpdatedAt = at.UTC()
	if order.Side == "buy" {
		s.ensureAccount(accountID).Balance += order.Price * int64(order.Quantity)
	}
	return *order, nil
}

func (s *Service) Orders(accountID string) []Order {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Order, 0)
	for _, order := range s.orders {
		if order.AccountID == accountID {
			result = append(result, *order)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func (s *Service) ensureAccount(accountID string) *Account {
	account := s.accounts[accountID]
	if account == nil {
		account = &Account{ID: accountID, Balance: 100_000}
		s.accounts[accountID] = account
	}
	return account
}
