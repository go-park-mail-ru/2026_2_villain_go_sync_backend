package seeker

import (
	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/profile"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/dto/structured"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/seekerrpc"
)

func seekerResponse(p *pb.SeekerProfile) profile.SeekerResponse {
	info := p.GetProfile()
	personal := p.GetPersonalInfo()
	contacts := p.GetContacts()
	prefs := p.GetPreferences()
	result := profile.SeekerResponse{
		ProfileResponse: profile.ProfileResponse{
			UserID: int(info.GetUserId()), Description: info.GetDescription(),
			CreatedAt: seekerrpc.Timestamp(info.GetCreatedAt()), UpdatedAt: seekerrpc.Timestamp(info.GetUpdatedAt()),
		},
		FirstName: personal.GetFirstName(), LastName: personal.GetLastName(), Phone: contacts.GetPhone(),
		CareerDetailsResponse: structured.NewCareerDetailsResponse(seekerrpc.CareerResponseFromProto(p.GetCareer())),
	}
	if personal != nil {
		result.City, result.AvatarURL = personal.City, personal.AvatarUrl
	}
	if contacts != nil {
		result.Messenger, result.ContactEmail = contacts.Messenger, contacts.ContactEmail
	}
	if prefs != nil {
		result.PreferredPosition, result.PreferredCities, result.WorkFormat = prefs.PreferredPosition, prefs.PreferredCities, prefs.WorkFormat
	}
	return result
}
