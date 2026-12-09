program hello;
var i: integer;
begin
  (* the border turns green, then the program counts *)
  poke($d020, 5);
  for i := 1 to 5 do
    writeln('Hello from Pascal ', i)
end.
