package models

import "time"

type FavoriteVacancy struct {
	Vacancy     Vacancy
	FavoritedAt time.Time
	Note        *string
}
