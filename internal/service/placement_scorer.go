package service

import (
	"math"
	"sort"

	"github.com/infradohq/infracore/internal/domain"
	"go.uber.org/zap"
)

// PlacementScore represents a scored seed cluster for placement.
type PlacementScore struct {
	SeedCluster *domain.SeedCluster
	Score       float64
	Reason      string
}

// PlacementScorer implements the scoring algorithm for seed selection.
type PlacementScorer struct {
	logger *zap.Logger
}

func NewPlacementScorer(logger *zap.Logger) *PlacementScorer {
	return &PlacementScorer{
		logger: logger,
	}
}

// ScoreSeeds scores all available seeds for a cluster placement request.
// Returns a sorted list of placement scores (highest score first).
func (s *PlacementScorer) ScoreSeeds(
	cluster *domain.Cluster,
	seeds []*domain.SeedCluster,
) []PlacementScore {
	scores := make([]PlacementScore, 0, len(seeds))

	cpuReq, ramReq, _ := cluster.ResourceRequirements()

	for _, seed := range seeds {
		score := s.scoreSeed(seed, cpuReq, ramReq)
		scores = append(scores, score)
	}

	// Sort by score descending
	sort.Slice(scores, func(i, j int) bool {
		return scores[i].Score > scores[j].Score
	})

	return scores
}

// SelectBestSeed returns the best seed for placement.
func (s *PlacementScorer) SelectBestSeed(scores []PlacementScore) (*PlacementScore, error) {
	if len(scores) == 0 {
		return nil, domain.ErrNoActiveSeeds
	}

	best := &scores[0]
	if best.Score <= 0 {
		return nil, domain.ErrNoActiveSeeds
	}

	s.logger.Info("Selected best seed for placement",
		zap.String("seed_uuid", best.SeedCluster.UUID.String()),
		zap.String("seed_slug", best.SeedCluster.Slug),
		zap.Float64("score", best.Score))

	return best, nil
}

// scoreSeed calculates the placement score for a single seed.
func (s *PlacementScorer) scoreSeed(seed *domain.SeedCluster, cpuReq, ramReq uint64) PlacementScore {
	score := PlacementScore{
		SeedCluster: seed,
		Score:       0.0,
		Reason:      "",
	}

	// Check basic eligibility
	// Note: Health check removed - CAPI will manage seed health
	if !seed.CanFit(cpuReq, ramReq) {
		score.Reason = "insufficient capacity"

		return score
	}

	// Calculate score based on resource availability
	// Higher score for more available resources after placement
	resourceScore := s.calculateResourceScore(seed, cpuReq, ramReq)
	totalScore := resourceScore

	score.Score = math.Round(totalScore*100) / 100 // Round to 2 decimal places
	score.Reason = "scored based on resource availability"

	s.logger.Debug("Scored seed for placement",
		zap.String("seed_uuid", seed.UUID.String()),
		zap.String("seed_slug", seed.Slug),
		zap.Float64("score", score.Score),
		zap.String("reason", score.Reason))

	return score
}

// calculateResourceScore scores based on available resources.
// Higher score for more available resources.
func (s *PlacementScorer) calculateResourceScore(seed *domain.SeedCluster, cpuReq, ramReq uint64) float64 {
	availCPU, availRAM := seed.AvailableResources()

	// Calculate the percentage of available resources after placement
	if seed.CPUCapacity == 0 || seed.RAMCapacity == 0 {
		return 0
	}

	cpuAvailPct := float64(availCPU-cpuReq) / float64(seed.CPUCapacity)
	ramAvailPct := float64(availRAM-ramReq) / float64(seed.RAMCapacity)

	// Average the percentages
	avgAvail := (cpuAvailPct + ramAvailPct) / 2.0

	return math.Max(0, avgAvail)
}
