package onboarding

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/fystack/multichain-indexer/b2b-platform/pkg/model"
	"github.com/fystack/multichain-indexer/b2b-platform/pkg/repository"
	"github.com/fystack/multichain-indexer/b2b-platform/pkg/wallet"
)

type OnboardRequest struct {
	BusinessID string `json:"businessId"`
}

type OnboardResponse struct {
	BusinessID string            `json:"businessId"`
	Addresses  map[string]string `json:"addresses"`
}

type OnboardingService struct {
	walletMgr *wallet.WalletManager
	repo      repository.Repository[model.WalletAddress]
}

func NewOnboardingService(mnemonic string, repo repository.Repository[model.WalletAddress]) (*OnboardingService, error) {
	mgr, err := wallet.NewWalletManager(mnemonic)
	if err != nil {
		return nil, err
	}
	return &OnboardingService{
		walletMgr: mgr,
		repo:      repo,
	}, nil
}

func (s *OnboardingService) HandleOnboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req OnboardRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// 1. Get next derivation index (simplified for MVP: use timestamp or counter)
	// In a real system, this would be a sequence in the DB
	index := uint32(1) 

	// 2. Derive addresses
	networks := []string{"sui", "solana", "base", "ethereum"}
	addresses := make(map[string]string)
	
	for _, net := range networks {
		addr, err := s.walletMgr.DeriveAddress(net, index)
		if err != nil {
			http.Error(w, fmt.Sprintf("Derivation failed for %s: %v", net, err), http.StatusInternalServerError)
			return
		}
		addresses[net] = addr
		
		// 3. Save to DB (mocking repo call for now)
		// s.repo.Save(addr, net, req.BusinessID, "USDC,USDT")
	}

	// 4. Return response
	resp := OnboardResponse{
		BusinessID: req.BusinessID,
		Addresses:  addresses,
	}
	
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
