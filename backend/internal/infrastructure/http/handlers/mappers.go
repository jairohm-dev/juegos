package handlers

import (
	"juegoimpostor.local/backend/internal/application/category"
	roomapp "juegoimpostor.local/backend/internal/application/room"
	"juegoimpostor.local/backend/internal/domain/device"
	"juegoimpostor.local/backend/internal/domain/room"
	"juegoimpostor.local/backend/internal/domain/user"
	"juegoimpostor.local/backend/internal/domain/wallet"
	"juegoimpostor.local/backend/internal/infrastructure/http/dto"
)

func ToUserResponse(u *user.User) dto.UserResponse {
	return dto.UserResponse{
		ID:           u.ID.String(),
		Name:         u.Name,
		Email:        u.Email,
		BirthDate:    u.BirthDate.Format("2006-01-02"),
		CountryCode:  u.CountryCode,
		CurrencyCode: u.CurrencyCode,
		AvatarURL:    u.AvatarURL,
		AvatarChar:   u.AvatarChar,
		AvatarBg:     u.AvatarBg,
		AvatarColor:  u.AvatarColor,
		LangCode:     u.LangCode,
		Balance:      u.Balance,
		Status:       string(u.Status),
		CreatedAt:    u.CreatedAt,
		UpdatedAt:    u.UpdatedAt,
	}
}

func ToDeviceResponse(d *device.Device) dto.DeviceResponse {
	ip := ""
	if d.IPAddress != nil {
		ip = d.IPAddress.String()
	}
	return dto.DeviceResponse{
		ID:            d.ID.String(),
		Platform:      string(d.Platform),
		DeviceName:    d.DeviceName,
		IPAddress:     ip,
		LocationLabel: d.LocationLabel,
		FirstSeenAt:   d.FirstSeenAt,
		LastSeenAt:    d.LastSeenAt,
		RevokedAt:     d.RevokedAt,
	}
}

func ToCategoryResponse(c *category.WithSubcategories) dto.CategoryResponse {
	subs := make([]dto.SubcategoryResponse, 0, len(c.Subcategories))
	for _, s := range c.Subcategories {
		subs = append(subs, dto.SubcategoryResponse{
			ID:          s.ID.String(),
			Slug:        s.Slug,
			Name:        s.Name,
			Description: s.Description,
			ImageURL:    s.ImageURL,
		})
	}
	return dto.CategoryResponse{
		ID:            c.Category.ID.String(),
		Slug:          c.Category.Slug,
		Name:          c.Category.Name,
		Description:   c.Category.Description,
		ImageURL:      c.Category.ImageURL,
		Subcategories: subs,
	}
}

func ToRoomResponse(r *room.Room, members []*room.Member, inviteLink, joinURL string) dto.RoomResponse {
	var privateMode *string
	if r.PrivateMode != nil {
		s := string(*r.PrivateMode)
		privateMode = &s
	}
	catIDs := make([]string, 0, len(r.CategoryIDs))
	for _, id := range r.CategoryIDs {
		catIDs = append(catIDs, id.String())
	}
	mDTOs := make([]dto.MemberDTO, 0, len(members))
	for _, m := range members {
		mDTOs = append(mDTOs, dto.MemberDTO{
			UserID:      m.UserID.String(),
			Name:        m.UserName,
			AvatarChar:  m.UserAvatarChar,
			AvatarBg:    m.UserAvatarBg,
			AvatarColor: m.UserAvatarColor,
			Status:      string(m.Status),
			JoinedAt:    m.JoinedAt,
			ApprovedAt:  m.ApprovedAt,
		})
	}
	return dto.RoomResponse{
		ID:               r.ID.String(),
		Code:             r.Code,
		OwnerID:          r.OwnerID.String(),
		Name:             r.Name,
		Status:           string(r.Status),
		MaxPlayers:       r.MaxPlayers,
		ImpostorsCount:   r.ImpostorsCount,
		DiscussionRounds: r.DiscussionRounds,
		Hint: dto.HintConfigDTO{
			ShowCategory:    r.Hint.ShowCategory,
			ShowFirstLetter: r.Hint.ShowFirstLetter,
			ShowLetterCount: r.Hint.ShowLetterCount,
			ShowWordHints:   r.Hint.ShowWordHints,
		},
		Visibility:   string(r.Visibility),
		PrivateMode:  privateMode,
		IsBetting:    r.IsBetting,
		BetAmount:    r.BetAmount,
		BetCurrency:  r.BetCurrency,
		InviteLink:   inviteLink,
		JoinURL:      joinURL,
		CategoryIDs:  catIDs,
		Members:      mDTOs,
		MembersCount: len(mDTOs),
		CreatedAt:    r.CreatedAt,
	}
}

// ApplyRoomExtras inyecta owner-info, conteo de miembros y nombres de categoría
// sobre un RoomResponse base. Llamar después de ToRoomResponse cuando el caller
// tiene los datos derivados disponibles (vía roomapp.LoadExtras / LoadExtrasBatch).
func ApplyRoomExtras(resp *dto.RoomResponse, ex roomapp.RoomExtras) {
	resp.OwnerName        = ex.OwnerName
	resp.OwnerAvatarChar  = ex.OwnerAvatarChar
	resp.OwnerAvatarBg    = ex.OwnerAvatarBg
	resp.OwnerAvatarColor = ex.OwnerAvatarColor
	if ex.MembersCount > 0 {
		resp.MembersCount = ex.MembersCount
	}
	resp.CategoryNames = ex.CategoryNames
}

func ToWalletTx(t *wallet.Transaction) dto.WalletTxResponse {
	var ref *string
	if t.ReferenceID != nil {
		s := t.ReferenceID.String()
		ref = &s
	}
	return dto.WalletTxResponse{
		ID:            t.ID.String(),
		Type:          string(t.Type),
		Amount:        t.Amount,
		Currency:      t.Currency,
		BalanceAfter:  t.BalanceAfter,
		ReferenceKind: t.ReferenceKind,
		ReferenceID:   ref,
		Metadata:      t.Metadata,
		CreatedAt:     t.CreatedAt,
	}
}
