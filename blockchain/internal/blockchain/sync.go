package blockchain

import (
	"context"
	"log/slog"
	"time"
)

const syncBatchLimit = 100

// SyncOnce queries all non-forked peers for higher chain heads, checks for forks, and pulls missing blocks (Section 8.8).
func (c *Consensus) SyncOnce(ctx context.Context) {
	peers := c.Peers()
	for id, u := range c.validatorPeers() {
		peers[id] = u // validators known only from the chain are sync sources too
	}
	if c.peerClient == nil || len(peers) == 0 {
		return
	}

	c.syncMu.Lock()
	defer c.syncMu.Unlock()

	for _, peerID := range c.sortedPeerIDs(peers) {
		if ctx.Err() != nil {
			return
		}
		if c.isPeerForked(peerID) {
			continue
		}
		c.syncWithPeer(ctx, peerID, peers[peerID])
	}
}

func (c *Consensus) syncWithPeer(ctx context.Context, peerID, peerURL string) {
	headCtx, cancel := context.WithTimeout(ctx, c.proposeTimeout)
	peerHead, err := c.peerClient.GetHead(headCtx, peerURL)
	cancel()
	if err != nil {
		c.logger.Debug("sync: peer unreachable", slog.String("peer_id", peerID), slog.Any("error", err))
		return
	}

	localHead := c.chain.Head()

	// Check fork at overlapping height <= local head.
	if peerHead.Height <= localHead.Height {
		localAtPeer, err := c.chain.GetBlock(ctx, peerHead.Height)
		if err == nil && localAtPeer.Hash != peerHead.Hash {
			c.markFork(peerID)
		}
		return
	}

	// Verify peer agrees with our local head hash before pulling higher blocks.
	checkCtx, checkCancel := context.WithTimeout(ctx, c.proposeTimeout)
	anchorBlocks, err := c.peerClient.GetBlocks(checkCtx, peerURL, localHead.Height, 1)
	checkCancel()
	if err != nil || len(anchorBlocks) == 0 {
		c.logger.Warn("sync: failed to verify anchor block from peer",
			slog.String("peer_id", peerID),
			slog.Uint64("height", localHead.Height),
			slog.Any("error", err),
		)
		return
	}
	if anchorBlocks[0].Hash != localHead.Hash {
		c.markFork(peerID)
		return
	}

	for {
		if ctx.Err() != nil {
			return
		}
		curHead := c.chain.Head()
		if curHead.Height >= peerHead.Height {
			return
		}

		fetchCtx, fetchCancel := context.WithTimeout(ctx, c.proposeTimeout*2)
		blocks, err := c.peerClient.GetBlocks(fetchCtx, peerURL, curHead.Height+1, syncBatchLimit)
		fetchCancel()
		if err != nil {
			c.logger.Warn("sync: failed to fetch blocks from peer",
				slog.String("peer_id", peerID),
				slog.Uint64("from", curHead.Height+1),
				slog.Any("error", err),
			)
			return
		}
		if len(blocks) == 0 {
			return
		}

		for _, blk := range blocks {
			if err := c.chain.CommitBlock(ctx, blk, ValidateReplay, 0); err != nil {
				c.logger.Error("sync: failed to commit synced block",
					slog.String("peer_id", peerID),
					slog.Uint64("height", blk.Height),
					slog.Any("error", err),
				)
				return
			}
			c.mempool.Remove(blk.Transactions)
			c.logger.Info("sync: committed block from peer",
				slog.String("peer_id", peerID),
				slog.Uint64("height", blk.Height),
				slog.String("block_hash", blk.Hash),
			)
		}
	}
}

func (c *Consensus) runSyncLoop(ctx context.Context) {
	ticker := time.NewTicker(c.syncInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.SyncOnce(ctx)
		case <-c.syncCh:
			c.SyncOnce(ctx)
		}
	}
}
