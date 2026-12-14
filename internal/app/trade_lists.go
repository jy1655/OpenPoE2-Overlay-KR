package app

import (
	"context"
	"log"
	"time"

	"poe2filter/internal/overlay"
)

// tradeListsEvery is how often the age of the trade site's lists is looked
// at. Nothing is fetched unless they are due.
const tradeListsEvery = 10 * time.Minute

// keepTradeLists fetches the trade site's lists again while the app stays
// open: once a day, and sooner when the game-data pack asks for it.
func (s *AppService) keepTradeLists(ctx context.Context) {
	tick := time.NewTicker(tradeListsEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			s.renewTradeLists(ctx)
		}
	}
}

// renewTradeLists is one look at the lists' age: the English lists and each
// language edition read so far. The windows are told when a list changed.
func (s *AppService) renewTradeLists(ctx context.Context) {
	var since time.Time
	if s.gamedata != nil {
		since = s.gamedata.TradeLists()
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	renewed := s.overlayCatalog.Renew(ctx, since)
	s.localeMu.Lock()
	stores := make([]*overlay.CatalogStore, 0, len(s.localeCatalogs))
	for _, store := range s.localeCatalogs {
		stores = append(stores, store)
	}
	s.localeMu.Unlock()
	for _, store := range stores {
		if store.Renew(ctx, since) {
			renewed = true
		}
	}
	if !renewed {
		return
	}
	log.Printf("trade lists: fetched again")
	if s.app != nil {
		s.app.Event.Emit("trade-catalog", true)
	}
}
