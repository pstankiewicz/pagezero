%option no_sysinit
%zeropage dontuse

main {
    sub start() {
        @($d020) = 5
        @($d021) = 6
        helper.work()
    }
}

helper {
    sub work() {
        ubyte i
        for i in 0 to 9 {
            @($0400+i) = i
        }
    }
}
