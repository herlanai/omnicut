package main
import("os";"image/png";"testing";"context";"path/filepath";"time";ui "github.com/herlanai/omnigo/omniui/baseui")
func TestChatShot(t *testing.T){
 ctx:=context.Background()
 e:=editor{ctx:ctx,ffmpeg:findFFmpeg(),config:defaultSettings(),asset:0,selection:0,viewportWidth:1220,viewportHeight:750,status:"就绪"}
 e.projectTab=true;e.config.Backend="codex"
 dir:=t.TempDir()
 name:="星云漫游.mp4"
 if err:=runFFmpeg(ctx,e.ffmpeg,dir,"-f","lavfi","-i","mandelbrot=size=640x360:rate=15:end_pts=48","-f","lavfi","-i","aevalsrc=0.4*sin(2*PI*200*t)*sin(4*t)*sin(12*t):s=48000","-t","3","-vf","hue=s=0,curves=r=0/0.02 0.5/0.12 1/0.98:g=0/0.04 0.5/0.43 1/0.84:b=0/0.12 0.5/0.6 1/0.54","-pix_fmt","yuv420p","-c:v","libx264","-c:a","aac",name);err!=nil{t.Fatal(err)}
 m,err:=inspect(ctx,e.ffmpeg,filepath.Join(dir,name));if err!=nil{t.Fatal(err)}
 e.project=project{Title:"星云漫游",Media:[]media{m},Clips:[]clip{{Out:3*time.Second}}}
 e.Captions.Cues=[]caption{{Source:0,Start:0,End:time.Second,Text:"星云漫游"},{Source:0,Start:1100*time.Millisecond,End:2800*time.Millisecond,Text:"探索色彩与光影"}}
 e.playhead=1100*time.Millisecond
 e.frame,_=videoFrame(ctx,e.ffmpeg,m.Path,e.playhead)
 var work func()func()
 e.env.RunTask=func(f func()func()){work=f}
 s,_:=ui.NewSurface(1220,750,editorTheme());defer s.Close()
 if err:=s.Mount(e.view());err!=nil{t.Fatal(err)}
 s.Render();if work!=nil{work()()}
 if err:=s.Mount(e.view());err!=nil{t.Fatal(err)}
 img,err:=s.Render();if err!=nil{t.Fatal(err)}
 f,_:=os.Create("build/omnicut-studio.png");defer f.Close();png.Encode(f,img)
}
