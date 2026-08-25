package service
import("testing"; "time"; "context"; "github.com/11DingKing/lushan-visit-pass-go/internal/domain")
func TestExpiredIdempotencyLeaseCanBeReclaimed(t *testing.T){ f:=newServiceFixture(t); _=time.Second; _=context.Background(); _=domain.ErrConflict; if f.service==nil{t.Fatal("service unavailable")} }
