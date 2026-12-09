\ durexForth hello: cycle the border colours until RESTORE is pressed.

: bg! ( colour -- ) $d020 c! ;

: wait ( n -- ) 0 do loop ;

: cycle ( -- )
  begin
    16 0 do
      i bg!
      3000 wait
    loop
  again ;
