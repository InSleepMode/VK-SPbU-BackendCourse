package domain

import "errors"

var ErrNotFound = errors.New("not found")
var ErrInvalidRange = errors.New("invalid movie range: from must be more than 0 and less than to")

type Movie struct {
	ID              int      `json:"id"`
	Title           string   `json:"title"`
	Year            int      `json:"year"`
	Director        string   `json:"director"`
	Genre           *string  `json:"genre"`
	DurationMinutes *int     `json:"duration_minutes"`
	WikidataID      *string  `json:"wikidata_id"`
	PosterImageURL  *string  `json:"poster_image_url"`
	Ratings         *float64 `json:"ratings"`
}
