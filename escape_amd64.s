//go:build !purego && !race

#include "textflag.h"

// The first three masks group NUL with BS, TAB with CR, and LF with Ctrl-Z.
DATA escapeMasks<>+0(SB)/8, $0xf7f7f7f7f7f7f7f7
DATA escapeMasks<>+8(SB)/8, $0xf7f7f7f7f7f7f7f7
DATA escapeMasks<>+16(SB)/8, $0xfbfbfbfbfbfbfbfb
DATA escapeMasks<>+24(SB)/8, $0xfbfbfbfbfbfbfbfb
DATA escapeMasks<>+32(SB)/8, $0xefefefefefefefef
DATA escapeMasks<>+40(SB)/8, $0xefefefefefefefef
DATA escapeMasks<>+48(SB)/8, $0x0909090909090909
DATA escapeMasks<>+56(SB)/8, $0x0909090909090909
DATA escapeMasks<>+64(SB)/8, $0x0a0a0a0a0a0a0a0a
DATA escapeMasks<>+72(SB)/8, $0x0a0a0a0a0a0a0a0a
DATA escapeMasks<>+80(SB)/8, $0x2222222222222222
DATA escapeMasks<>+88(SB)/8, $0x2222222222222222
DATA escapeMasks<>+96(SB)/8, $0x2727272727272727
DATA escapeMasks<>+104(SB)/8, $0x2727272727272727
DATA escapeMasks<>+112(SB)/8, $0x5c5c5c5c5c5c5c5c
DATA escapeMasks<>+120(SB)/8, $0x5c5c5c5c5c5c5c5c
GLOBL escapeMasks<>(SB), RODATA|NOPTR, $128

// s contains a nonempty multiple of 16 bytes.
TEXT ·scanEscapeBlocks(SB), NOSPLIT, $0-24
	MOVQ s_base+0(FP), SI
	MOVQ s_len+8(FP), DX
	XORQ CX, CX
	MOVOU escapeMasks<>+0(SB), X7
	MOVOU escapeMasks<>+16(SB), X8
	MOVOU escapeMasks<>+32(SB), X9
	MOVOU escapeMasks<>+48(SB), X10
	MOVOU escapeMasks<>+64(SB), X11
	MOVOU escapeMasks<>+80(SB), X12
	MOVOU escapeMasks<>+96(SB), X13
	MOVOU escapeMasks<>+112(SB), X14
	PXOR X15, X15

loop:
	MOVOU (SI)(CX*1), X0
	MOVO X0, X1
	MOVO X0, X2
	MOVO X0, X3
	MOVO X0, X4
	MOVO X0, X5

	PAND X7, X1
	PAND X8, X2
	PAND X9, X3
	PCMPEQB X15, X1
	PCMPEQB X10, X2
	PCMPEQB X11, X3
	PCMPEQB X12, X4
	PCMPEQB X13, X5
	PCMPEQB X14, X0

	POR X2, X1
	POR X4, X3
	POR X0, X5
	POR X3, X1
	POR X5, X1
	PMOVMSKB X1, AX
	TESTL AX, AX
	JNE found

	ADDQ $16, CX
	CMPQ DX, CX
	JNE loop
	MOVQ CX, ret+16(FP)
	RET

found:
	BSFL AX, AX
	ADDQ AX, CX
	MOVQ CX, ret+16(FP)
	RET
