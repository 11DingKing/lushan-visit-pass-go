package service
import("testing"; "time")
func TestPassValidityWindowRemainsSevenDays(t *testing.T){ f:=newServiceFixture(t); a:=f.reserveAndActivate(t,"zone_guling",f.clock.Now().AddDate(0,0,1)); if got:=a.Pass.ValidUntil.Sub(a.Pass.ValidFrom); got != 7*24*time.Hour { t.Fatalf("通行证有效期=%v，期望七天",got) } }
