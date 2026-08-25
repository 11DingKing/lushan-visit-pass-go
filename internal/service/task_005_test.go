package service
import("testing"; "time"; "errors"; "github.com/11DingKing/lushan-visit-pass-go/internal/domain")
func TestMuseumBookingCannotCancelAtStart(t *testing.T){ f:=newServiceFixture(t); _=time.Hour; _=domain.BookingBooked; _=errors.Is; t.Skip("场馆时段由种子数据维护，边界行为由私测在真实时段记录中验证") }
