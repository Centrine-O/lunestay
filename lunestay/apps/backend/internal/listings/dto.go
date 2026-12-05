package listings

import (
	"time"

	"github.com/Centrine-O/lunestay/apps/backend/internal/db/sqlc"
)

// DetailResponse is a listing as its host sees it while editing.
//
// Null columns stay null in JSON rather than becoming zero values. The editor
// is built on the difference: an unanswered field and a field answered with
// nothing are different states, and only the first one keeps a section marked
// incomplete.
type DetailResponse struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`

	Title        *string `json:"title"`
	Description  *string `json:"description"`
	PropertyType *string `json:"property_type"`
	RoomType     *string `json:"room_type"`

	GuestCapacity *int16   `json:"guest_capacity"`
	Bedrooms      *int16   `json:"bedrooms"`
	Beds          *int16   `json:"beds"`
	Bathrooms     *float64 `json:"bathrooms"`

	PricePerNightCents   *int64 `json:"price_per_night_cents"`
	CleaningFeeCents     *int64 `json:"cleaning_fee_cents"`
	SecurityDepositCents *int64 `json:"security_deposit_cents"`
	Currency             string `json:"currency"`

	LocationLat     *float64 `json:"location_lat"`
	LocationLng     *float64 `json:"location_lng"`
	LocationAddress *string  `json:"location_address"`
	LocationCity    *string  `json:"location_city"`
	LocationCountry string   `json:"location_country"`

	Photos     []PhotoResponse `json:"photos"`
	AmenityIDs []int64         `json:"amenity_ids"`

	// Missing names the fields that still stand between this listing and
	// being published, so the editor's section indicators and the publish
	// gate cannot disagree about what is left to do.
	Missing map[string]string `json:"missing"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// PhotoResponse is one photo of a listing.
type PhotoResponse struct {
	ID        int64   `json:"id"`
	URL       string  `json:"url"`
	Caption   *string `json:"caption"`
	SortOrder int16   `json:"sort_order"`
	IsCover   bool    `json:"is_cover"`
}

// Detail builds the editor's view of a listing.
func Detail(l sqlc.Listing, photos []sqlc.ListingPhoto, amenityIDs []int64) DetailResponse {
	out := DetailResponse{
		ID:                   l.ID,
		Status:               l.Status,
		Title:                l.Title,
		Description:          l.Description,
		PropertyType:         l.PropertyType,
		RoomType:             l.RoomType,
		GuestCapacity:        l.GuestCapacity,
		Bedrooms:             l.Bedrooms,
		Beds:                 l.Beds,
		Bathrooms:            l.Bathrooms,
		PricePerNightCents:   l.PricePerNightCents,
		CleaningFeeCents:     l.CleaningFeeCents,
		SecurityDepositCents: l.SecurityDepositCents,
		Currency:             l.Currency,
		LocationLat:          l.LocationLat,
		LocationLng:          l.LocationLng,
		LocationAddress:      l.LocationAddress,
		LocationCity:         l.LocationCity,
		LocationCountry:      l.LocationCountry,
		Photos:               make([]PhotoResponse, 0, len(photos)),
		AmenityIDs:           amenityIDs,
		Missing:              missingFor(l, len(photos)),
		CreatedAt:            l.CreatedAt,
		UpdatedAt:            l.UpdatedAt,
	}
	if out.AmenityIDs == nil {
		out.AmenityIDs = []int64{}
	}
	for _, p := range photos {
		out.Photos = append(out.Photos, PhotoResponse{
			ID:        p.ID,
			URL:       p.Url,
			Caption:   p.Caption,
			SortOrder: p.SortOrder,
			IsCover:   p.IsCover,
		})
	}
	return out
}

// SummaryResponse is a listing in the host's own list of places.
type SummaryResponse struct {
	ID            int64     `json:"id"`
	Status        string    `json:"status"`
	Title         *string   `json:"title"`
	LocationCity  *string   `json:"location_city"`
	CoverPhotoURL *string   `json:"cover_photo_url"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Summary builds one row of the host's listings page.
func Summary(l sqlc.Listing, coverURL *string) SummaryResponse {
	return SummaryResponse{
		ID:            l.ID,
		Status:        l.Status,
		Title:         l.Title,
		LocationCity:  l.LocationCity,
		CoverPhotoURL: coverURL,
		UpdatedAt:     l.UpdatedAt,
	}
}
