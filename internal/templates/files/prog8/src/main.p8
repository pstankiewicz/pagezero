; Cycles the border colour.
%zeropage basicsafe

main {
    sub start() {
        ubyte colour

        @($d021) = 0
        repeat {
            for colour in 0 to 15 {
                @($d020) = colour
                repeat 3000 {
                    @($d021) = 0    ; keeps the delay loop from being empty
                }
            }
        }
    }
}
