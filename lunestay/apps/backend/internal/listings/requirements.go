package listings

import "github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"

// What a listing needs before it can be published.
//
// This table is written once and read by three things: the publish gate, the
// editor's per-section indicators (through DetailResponse.Missing), and the
// tests. They cannot drift apart, which matters because a host who is told
// they are finished and then refused has been lied to by one of them.
//
// Photos are counted separately: they live in another table, which is also why
// migration 003's constraint cannot check them.
var requirements = []struct {
	field   string
	message string
	present func(sqlc.Listing) bool
}{
	{"title", "Give your place a title.",
		func(l sqlc.Listing) bool { return l.Title != nil && *l.Title != "" }},
	{"description", "Describe your place.",
		func(l sqlc.Listing) bool { return l.Description != nil && *l.Description != "" }},
	{"property_type", "Say what kind of place this is.",
		func(l sqlc.Listing) bool { return l.PropertyType != nil }},
	{"room_type", "Say what a guest gets - the whole place, or a room.",
		func(l sqlc.Listing) bool { return l.RoomType != nil }},
	{"guest_capacity", "Say how many guests can stay.",
		func(l sqlc.Listing) bool { return l.GuestCapacity != nil }},
	{"location_lat", "Put a pin on the map.",
		func(l sqlc.Listing) bool { return l.LocationLat != nil && l.LocationLng != nil }},
	{"location_address", "Add the street address.",
		func(l sqlc.Listing) bool { return l.LocationAddress != nil && *l.LocationAddress != "" }},
	{"price_per_night_cents", "Set a price per night.",
		func(l sqlc.Listing) bool { return l.PricePerNightCents != nil }},
}

// missingFor returns the fields standing between a listing and publication,
// each with a message a host can act on. An empty map means it is ready.
func missingFor(l sqlc.Listing, photoCount int) map[string]string {
	missing := map[string]string{}
	for _, r := range requirements {
		if !r.present(l) {
			missing[r.field] = r.message
		}
	}
	if photoCount == 0 {
		missing["photos"] = "Add at least one photo."
	}
	return missing
}
