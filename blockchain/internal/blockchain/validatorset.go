package blockchain

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Validator governance transactions: anyone may join directly as a validator (self-signed),
// while removal of misbehaving/offline validators still requires a majority vote.
const (
	TxValidatorJoinRequested = "VALIDATOR_JOIN_REQUESTED"
	TxValidatorVote          = "VALIDATOR_VOTE"
)

// Vote actions carried by VALIDATOR_VOTE.
const (
	VoteAdd    = "ADD"    // approve a pending application
	VoteReject = "REJECT" // discard a pending application
	VoteRemove = "REMOVE" // remove an existing validator
)

// Governance receipt events and rejection codes.
const (
	EventValidatorApplied    = "VALIDATOR_APPLIED"
	EventValidatorAdded      = "VALIDATOR_ADDED"
	EventValidatorRemoved    = "VALIDATOR_REMOVED"
	EventApplicationRejected = "VALIDATOR_APPLICATION_REJECTED"

	CodeGovInvalidPayload = "GOV_INVALID_PAYLOAD"
	CodeGovAlreadyMember  = "GOV_ALREADY_MEMBER"
	CodeGovAlreadyApplied = "GOV_ALREADY_APPLIED"
	CodeGovIDTaken        = "GOV_ID_TAKEN"
	CodeGovNotValidator   = "GOV_SIGNER_NOT_VALIDATOR"
	CodeGovNoApplication  = "GOV_NO_APPLICATION"
	CodeGovNotMember      = "GOV_NOT_MEMBER"
	CodeGovLastValidator  = "GOV_LAST_VALIDATOR"
	CodeGovDuplicateVote  = "GOV_DUPLICATE_VOTE"
)

// ids end up in "id=url" peer entries and DNS TXT records, so keep them to a safe charset.
var validatorIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// ValidatorJoinPayload is the payload of VALIDATOR_JOIN_REQUESTED; the tx is signed by PublicKey itself.
type ValidatorJoinPayload struct {
	ValidatorID  string `json:"validator_id"`
	PublicKey    string `json:"public_key"`
	URL          string `json:"url"`
	Organization string `json:"organization"`
}

// ValidatorVotePayload is the payload of VALIDATOR_VOTE, signed by a current validator.
type ValidatorVotePayload struct {
	CandidateID string `json:"candidate_id"`
	Action      string `json:"action"`
}

// ValidatorInfo describes a validator or applicant.
type ValidatorInfo struct {
	ID           string `json:"id"`
	PublicKey    string `json:"public_key"`
	URL          string `json:"url,omitempty"`
	Organization string `json:"organization,omitempty"`
}

// ValidatorSetSnapshot is the public view of the on-chain validator set.
type ValidatorSetSnapshot struct {
	Quorum       int                 `json:"quorum"`
	Validators   []ValidatorInfo     `json:"validators"`
	Applications []ValidatorInfo     `json:"applications"`
	Votes        map[string][]string `json:"votes"` // "ACTION:candidate" -> voters
}

type validatorState struct {
	members      map[string]ValidatorInfo
	applications map[string]ValidatorInfo
	keys         map[string]ed25519.PublicKey   // append-only id -> key registry (members, ex-members, applicants)
	votes        map[string]map[string]struct{} // action + "\x00" + candidate -> voter ids
}

func (s *validatorState) clone() *validatorState {
	out := &validatorState{
		members:      maps.Clone(s.members),
		applications: maps.Clone(s.applications),
		keys:         maps.Clone(s.keys),
		votes:        make(map[string]map[string]struct{}, len(s.votes)),
	}
	for k, voters := range s.votes {
		out.votes[k] = maps.Clone(voters)
	}
	return out
}

// ValidatorSet is the validator membership derived from genesis plus committed governance transactions.
// Changes in block H take effect for block H+1 (block H itself is checked against the pre-block set).
type ValidatorSet struct {
	mu    sync.RWMutex
	state *validatorState
}

// NewValidatorSet seeds the set from genesis validators.
func NewValidatorSet(g *Genesis) *ValidatorSet {
	st := &validatorState{
		members:      map[string]ValidatorInfo{},
		applications: map[string]ValidatorInfo{},
		keys:         map[string]ed25519.PublicKey{},
		votes:        map[string]map[string]struct{}{},
	}
	for _, v := range g.Validators {
		pub, ok := g.ValidatorPubKey(v.ID)
		if !ok {
			continue
		}
		st.members[v.ID] = ValidatorInfo{ID: v.ID, PublicKey: v.PublicKey}
		st.keys[v.ID] = pub
	}
	return &ValidatorSet{state: st}
}

// IsMember reports whether id is a current validator.
func (s *ValidatorSet) IsMember(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.state.members[id]
	return ok
}

// MemberKey returns the public key of a current validator.
func (s *ValidatorSet) MemberKey(id string) (ed25519.PublicKey, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, ok := s.state.members[id]; !ok {
		return nil, false
	}
	pub, ok := s.state.keys[id]
	return pub, ok
}

// knownKey returns the registered key of any id ever seen (append-only, so a tx valid once stays valid).
func (s *ValidatorSet) knownKey(id string) (ed25519.PublicKey, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	pub, ok := s.state.keys[id]
	return pub, ok
}

// Members returns current validators sorted by id (the leader rotation order).
func (s *ValidatorSet) Members() []ValidatorInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedInfos(s.state.members)
}

// Quorum returns the majority threshold floor(N/2)+1 of the current set.
func (s *ValidatorSet) Quorum() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.state.members)/2 + 1
}

// Snapshot returns a copy of the set for APIs.
func (s *ValidatorSet) Snapshot() ValidatorSetSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	votes := make(map[string][]string, len(s.state.votes))
	for k, voters := range s.state.votes {
		action, cand, _ := strings.Cut(k, "\x00")
		ids := make([]string, 0, len(voters))
		for v := range voters {
			ids = append(ids, v)
		}
		slices.Sort(ids)
		votes[action+":"+cand] = ids
	}
	return ValidatorSetSnapshot{
		Quorum:       len(s.state.members)/2 + 1,
		Validators:   sortedInfos(s.state.members),
		Applications: sortedInfos(s.state.applications),
		Votes:        votes,
	}
}

func sortedInfos(m map[string]ValidatorInfo) []ValidatorInfo {
	out := make([]ValidatorInfo, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b ValidatorInfo) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	return out
}

func voteKey(action, candidate string) string { return action + "\x00" + candidate }

// IsGovernanceTx reports whether txType is handled by the validator set rather than the smart contract.
func IsGovernanceTx(txType string) bool {
	return txType == TxValidatorJoinRequested || txType == TxValidatorVote
}

// parseJoin validates a join request statelessly (immutable rules only, so mempool and block checks agree).
func parseJoin(tx Transaction) (ValidatorJoinPayload, ed25519.PublicKey, error) {
	var p ValidatorJoinPayload
	if err := json.Unmarshal(tx.Payload, &p); err != nil {
		return p, nil, err
	}
	if !validatorIDPattern.MatchString(p.ValidatorID) || p.ValidatorID != tx.Signer {
		return p, nil, errors.New("validator_id must match signer and [A-Za-z0-9._-]{1,64}")
	}
	pub, err := DecodePublicKey(p.PublicKey)
	if err != nil {
		return p, nil, err
	}
	u, err := url.Parse(p.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return p, nil, errors.New("url must be an absolute http(s) URL")
	}
	return p, pub, nil
}

func parseVote(tx Transaction) (ValidatorVotePayload, error) {
	var p ValidatorVotePayload
	if err := json.Unmarshal(tx.Payload, &p); err != nil {
		return p, err
	}
	if p.CandidateID == "" || (p.Action != VoteAdd && p.Action != VoteReject && p.Action != VoteRemove) {
		return p, errors.New("vote needs candidate_id and action ADD|REJECT|REMOVE")
	}
	return p, nil
}

func (s *validatorState) apply(tx Transaction) Receipt {
	reject := func(code string) Receipt {
		return Receipt{TxHash: tx.Hash, Status: ReceiptRejected, Codes: []string{code}}
	}
	accept := func(event string) Receipt {
		return Receipt{TxHash: tx.Hash, Status: ReceiptAccepted, Codes: []string{}, Event: event}
	}

	switch tx.Type {
	case TxValidatorJoinRequested:
		p, pub, err := parseJoin(tx)
		if err != nil {
			return reject(CodeGovInvalidPayload)
		}
		if _, ok := s.members[p.ValidatorID]; ok {
			return reject(CodeGovAlreadyMember)
		}
		if known, ok := s.keys[p.ValidatorID]; ok && !known.Equal(pub) {
			return reject(CodeGovIDTaken)
		}
		s.keys[p.ValidatorID] = pub
		delete(s.applications, p.ValidatorID)
		for _, a := range []string{VoteAdd, VoteReject, VoteRemove} {
			delete(s.votes, voteKey(a, p.ValidatorID))
		}
		s.members[p.ValidatorID] = ValidatorInfo{
			ID: p.ValidatorID, PublicKey: p.PublicKey, URL: p.URL, Organization: p.Organization,
		}
		return accept(EventValidatorAdded)

	case TxValidatorVote:
		p, err := parseVote(tx)
		if err != nil {
			return reject(CodeGovInvalidPayload)
		}
		if _, ok := s.members[tx.Signer]; !ok {
			return reject(CodeGovNotValidator)
		}
		switch p.Action {
		case VoteAdd, VoteReject:
			if _, ok := s.applications[p.CandidateID]; !ok {
				return reject(CodeGovNoApplication)
			}
		case VoteRemove:
			if _, ok := s.members[p.CandidateID]; !ok {
				return reject(CodeGovNotMember)
			}
			if len(s.members) == 1 {
				return reject(CodeGovLastValidator)
			}
		}

		key := voteKey(p.Action, p.CandidateID)
		voters := s.votes[key]
		if voters == nil {
			voters = map[string]struct{}{}
			s.votes[key] = voters
		}
		if _, dup := voters[tx.Signer]; dup {
			return reject(CodeGovDuplicateVote)
		}
		voters[tx.Signer] = struct{}{}

		// Only votes from current members count (a removed validator's earlier votes expire).
		count := 0
		for v := range voters {
			if _, ok := s.members[v]; ok {
				count++
			}
		}
		if count < len(s.members)/2+1 {
			return accept("")
		}

		event := ""
		switch p.Action {
		case VoteAdd:
			s.members[p.CandidateID] = s.applications[p.CandidateID]
			delete(s.applications, p.CandidateID)
			event = EventValidatorAdded
		case VoteReject:
			delete(s.applications, p.CandidateID)
			event = EventApplicationRejected
		case VoteRemove:
			delete(s.members, p.CandidateID)
			event = EventValidatorRemoved
		}
		for _, a := range []string{VoteAdd, VoteReject, VoteRemove} {
			delete(s.votes, voteKey(a, p.CandidateID))
		}
		return accept(event)
	}
	return reject(CodeGovInvalidPayload)
}

// governanceExecutor applies governance txs to the validator set and everything else to the
// smart contract executor, merging receipts in block order. Both commit only after the block is stored.
type governanceExecutor struct {
	inner Executor
	set   *ValidatorSet
}

func (g *governanceExecutor) Execute(txs []Transaction, blockTimeMs int64) ([]Receipt, func(), error) {
	g.set.mu.RLock()
	next := g.set.state.clone()
	g.set.mu.RUnlock()

	receipts := make([]Receipt, len(txs))
	other := []Transaction{}
	otherIdx := []int{}
	for i, tx := range txs {
		if IsGovernanceTx(tx.Type) {
			receipts[i] = next.apply(tx)
			continue
		}
		other = append(other, tx)
		otherIdx = append(otherIdx, i)
	}

	// Always call the inner executor (even with no txs) so its per-block state stays aligned with chain height.
	innerReceipts, innerCommit, err := g.inner.Execute(other, blockTimeMs)
	if err != nil {
		return nil, nil, err
	}
	if len(innerReceipts) != len(other) {
		return nil, nil, fmt.Errorf("executor returned %d receipts for %d txs", len(innerReceipts), len(other))
	}
	for j, idx := range otherIdx {
		receipts[idx] = innerReceipts[j]
	}

	commit := func() {
		if innerCommit != nil {
			innerCommit()
		}
		g.set.mu.Lock()
		g.set.state = next
		g.set.mu.Unlock()
	}
	return receipts, commit, nil
}

// NewGovernanceTx builds and signs a governance transaction with a random nonce.
func NewGovernanceTx(chainID, txType, signer string, payload any, priv ed25519.PrivateKey, nowMs int64) (Transaction, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Transaction{}, err
	}
	tx := Transaction{
		ChainID:     chainID,
		Type:        txType,
		Signer:      signer,
		Actor:       signer,
		ActorRole:   RoleSystem,
		Nonce:       rand.Text(),
		TimestampMs: nowMs,
		Payload:     raw,
	}
	if err := SignTransaction(&tx, priv); err != nil {
		return Transaction{}, err
	}
	return tx, nil
}
