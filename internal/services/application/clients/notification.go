package clients

import (
	"context"

	pb "github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/gen/go/notification/v1"
	"github.com/go-park-mail-ru/2026_2_villain_go_sync_backend/internal/shared/models"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Notifications struct{ Client pb.NotificationServiceClient }

func (n Notifications) Publish(ctx context.Context, event models.ApplicationEvent) error {
	_, err := n.Client.Publish(ctx, &pb.ApplicationEvent{
		EventId: event.ID, RecipientId: event.RecipientID, Code: event.Code, VacancyTitle: event.VacancyTitle,
		ApplicationId: event.ApplicationID, VacancyId: event.VacancyID, OccurredAt: timestamppb.New(event.OccurredAt),
	})
	return err
}
