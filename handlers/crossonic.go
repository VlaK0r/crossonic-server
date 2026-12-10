package handlers

import (
	"github.com/go-chi/chi/v5"
)

func (h *Handler) registerCrossonicRoutes(r chi.Router) {
	r.Use(h.subsonicMiddleware)
	registerRoute(r, "/connectListenBrainz", h.handleConnectListenbrainz)
	registerRoute(r, "/updateListenBrainzConfig", h.handleUpdateListenbrainzConfig)
	registerRoute(r, "/getListenBrainzConfig", h.handleGetListenbrainzConfig)
	registerRoute(r, "/setPlaylistCover", h.handleSetPlaylistCover)
	registerRoute(r, "/getRecap", h.handleGetRecap)
	registerRoute(r, "/getTopSongsRecap", h.handleGetTopSongsRecap)
	registerRoute(r, "/getServerStats", h.handleGetServerStats)
	registerRoute(r, "/getAppearsOn", h.handleGetAppearsOn)
	registerRoute(r, "/getSongs", h.handleGetSongs)
	registerRoute(r, "/getAlternateAlbumVersions", h.handleGetAlternateAlbumVersions)
	registerRoute(r, "/getQueues", h.handleGetQueues)
	registerRoute(r, "/getQueue", h.handleGetQueue)
	registerRoute(r, "/saveQueue", h.handleSaveQueue)
	registerRoute(r, "/deleteQueue", h.handleDeleteQueue)
}
