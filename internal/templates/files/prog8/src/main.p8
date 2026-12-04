; Cycles the border colour.
%zeropage basicsafe

main {
    sub start() {
        ubyte colour
        uword i

        @($d021) = 0
        repeat {
            for colour in 0 to 15 {
                @($d020) = colour
                for i in 0 to 3000 {
                    @($d021) = 0    ; keeps the delay loop from being empty
                }
            }
        }
    }
}
