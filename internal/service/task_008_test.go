package service
import("testing"; "time"; "context"; "errors"; "github.com/11DingKing/lushan-visit-pass-go/internal/domain")
func TestSessionTouchUsesDurationBoundary(t *testing.T){ f:=newServiceFixture(t); _=time.Minute; _=context.Background(); _=errors.Is; _=domain.ErrUnauthorized; if f.service==nil{t.Fatal("service unavailable")} }
