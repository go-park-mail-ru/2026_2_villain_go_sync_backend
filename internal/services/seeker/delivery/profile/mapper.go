package profile

import (
	"fmt"

	seekerv1 "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/seeker/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/seekerrpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func toProtoSeekerProfile(profile models.SeekerProfile) *seekerv1.SeekerProfile {
	var avatarURL *string
	if key := profile.PersonalInfo.AvatarKey; key != nil && *key != "" {
		url := fmt.Sprintf("/api/seekers/%d/avatar", profile.Profile.UserID)
		avatarURL = &url
	}
	return &seekerv1.SeekerProfile{
		Profile: &seekerv1.SeekerProfile_Profile{
			UserId:      int64(profile.Profile.UserID),
			Description: profile.Profile.Description,
			CreatedAt:   timestamppb.New(profile.Profile.CreatedAt),
			UpdatedAt:   timestamppb.New(profile.Profile.UpdatedAt),
		},
		PersonalInfo: &seekerv1.SeekerProfile_PersonalInfo{
			FirstName: profile.PersonalInfo.FirstName,
			LastName:  profile.PersonalInfo.LastName,
			City:      profile.PersonalInfo.City,
			AvatarUrl: avatarURL,
		},
		Contacts: &seekerv1.SeekerProfile_Contacts{
			Phone:        profile.Contacts.Phone,
			Messenger:    profile.Contacts.Messenger,
			ContactEmail: profile.Contacts.ContactEmail,
		},
		Preferences: &seekerv1.SeekerProfile_Preferences{
			PreferredPosition: profile.Preferences.PreferredPosition,
			PreferredCities:   profile.Preferences.PreferredCities,
			WorkFormat:        (*string)(profile.Preferences.WorkFormat),
		},
		Career: seekerrpc.CareerToProto(profile.Career),
	}
}
