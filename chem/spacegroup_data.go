// Space-group operation data provenance and license:
//
// Operations were generated offline from spglib v2.6.0 (src/spg_database.c,
// spgdb_get_spacegroup_operations), https://github.com/spglib/spglib/tree/v2.6.0
// Standard conventional settings are those with "Sub No. = 1" (the ITA
// notation setting) in Seto's space-group table, https://yseto.net/en/sg/sg1,
// cross-checked against IT space-group numbers 1..230. Translations are exact
// reduced fractions; within each group operations are ordered with identity
// first, then lexicographically by rotation matrix and translation modulo 1.
//
// The operation database and Hall setting data are covered by the spglib
// license below (from https://github.com/spglib/spglib/blob/v2.6.0/COPYING):
//
// Copyright (c) 2024, Spglib team
//
// Redistribution and use in source and binary forms, with or without
// modification, are permitted provided that the following conditions
// are met:
//
// * Redistributions of source code must retain the above copyright
//   notice, this list of conditions and the following disclaimer.
// * Redistributions in binary form must reproduce the above copyright
//   notice, this list of conditions and the following disclaimer in the
//   documentation and/or other materials provided with the distribution.
// * Neither the name of the <organization> nor the
//   names of its contributors may be used to endorse or promote products
//   derived from this software without specific prior written permission.
//
// THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
// "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
// LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
// A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL <COPYRIGHT
// HOLDER> BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL,
// EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT LIMITED TO,
// PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE, DATA, OR
// PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY THEORY OF
// LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT (INCLUDING
// NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
// SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

package chem

type standardSpaceGroupRecord struct {
	itNumber   int
	hallNumber int
	hallSymbol string
	shortHM    string
	fullHM     string
	ops        string
}

// standardSpaceGroups contains exactly one standard conventional setting for
// each International Tables space-group number 1..230. See license above.
var standardSpaceGroups = [...]standardSpaceGroupRecord{
	{itNumber: 1, hallNumber: 1, hallSymbol: "P 1", shortHM: "P1", fullHM: "P 1",
		ops: "x,y,z"},
	{itNumber: 2, hallNumber: 2, hallSymbol: "-P 1", shortHM: "P-1", fullHM: "P -1",
		ops: "x,y,z;-x,-y,-z"},
	{itNumber: 3, hallNumber: 3, hallSymbol: "P 2y", shortHM: "P2", fullHM: "P 1 2 1",
		ops: "x,y,z;-x,y,-z"},
	{itNumber: 4, hallNumber: 6, hallSymbol: "P 2yb", shortHM: "P2_1", fullHM: "P 1 2_1 1",
		ops: "x,y,z;-x,y+1/2,-z"},
	{itNumber: 5, hallNumber: 9, hallSymbol: "C 2y", shortHM: "C2", fullHM: "C 1 2 1",
		ops: "x,y,z;-x,y,-z;-x+1/2,y+1/2,-z;x+1/2,y+1/2,z"},
	{itNumber: 6, hallNumber: 18, hallSymbol: "P -2y", shortHM: "Pm", fullHM: "P 1 m 1",
		ops: "x,y,z;x,-y,z"},
	{itNumber: 7, hallNumber: 21, hallSymbol: "P -2yc", shortHM: "Pc", fullHM: "P 1 c 1",
		ops: "x,y,z;x,-y,z+1/2"},
	{itNumber: 8, hallNumber: 30, hallSymbol: "C -2y", shortHM: "Cm", fullHM: "C 1 m 1",
		ops: "x,y,z;x,-y,z;x+1/2,-y+1/2,z;x+1/2,y+1/2,z"},
	{itNumber: 9, hallNumber: 39, hallSymbol: "C -2yc", shortHM: "Cc", fullHM: "C 1 c 1",
		ops: "x,y,z;x,-y,z+1/2;x+1/2,-y+1/2,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 10, hallNumber: 57, hallSymbol: "-P 2y", shortHM: "P2/m", fullHM: "P 1 2/m 1",
		ops: "x,y,z;-x,-y,-z;-x,y,-z;x,-y,z"},
	{itNumber: 11, hallNumber: 60, hallSymbol: "-P 2yb", shortHM: "P2_1/m", fullHM: "P 1 2_1/m 1",
		ops: "x,y,z;-x,-y,-z;-x,y+1/2,-z;x,-y+1/2,z"},
	{itNumber: 12, hallNumber: 63, hallSymbol: "-C 2y", shortHM: "C2/m", fullHM: "C 1 2/m 1",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z;-x,y,-z;-x+1/2,y+1/2,-z;x,-y,z;" +
			"x+1/2,-y+1/2,z;x+1/2,y+1/2,z"},
	{itNumber: 13, hallNumber: 72, hallSymbol: "-P 2yc", shortHM: "P2/c", fullHM: "P 1 2/c 1",
		ops: "x,y,z;-x,-y,-z;-x,y,-z+1/2;x,-y,z+1/2"},
	{itNumber: 14, hallNumber: 81, hallSymbol: "-P 2ybc", shortHM: "P2_1/c", fullHM: "P 1 2_1/c 1",
		ops: "x,y,z;-x,-y,-z;-x,y+1/2,-z+1/2;x,-y+1/2,z+1/2"},
	{itNumber: 15, hallNumber: 90, hallSymbol: "-C 2yc", shortHM: "C2/c", fullHM: "C 1 2/c 1",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z;-x,y,-z+1/2;-x+1/2,y+1/2,-z+1/2;x,-y,z+1/2;" +
			"x+1/2,-y+1/2,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 16, hallNumber: 108, hallSymbol: "P 2 2", shortHM: "P222", fullHM: "P 2 2 2",
		ops: "x,y,z;-x,-y,z;-x,y,-z;x,-y,-z"},
	{itNumber: 17, hallNumber: 109, hallSymbol: "P 2c 2", shortHM: "P222_1", fullHM: "P 2 2 2_1",
		ops: "x,y,z;-x,-y,z+1/2;-x,y,-z+1/2;x,-y,-z"},
	{itNumber: 18, hallNumber: 112, hallSymbol: "P 2 2ab", shortHM: "P2_12_12", fullHM: "P 2_1 2_1 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,-z;x+1/2,-y+1/2,-z"},
	{itNumber: 19, hallNumber: 115, hallSymbol: "P 2ac 2ab", shortHM: "P2_12_12_1", fullHM: "P 2_1 2_1 2_1",
		ops: "x,y,z;-x+1/2,-y,z+1/2;-x,y+1/2,-z+1/2;x+1/2,-y+1/2,-z"},
	{itNumber: 20, hallNumber: 116, hallSymbol: "C 2c 2", shortHM: "C222_1", fullHM: "C 2 2 2_1",
		ops: "x,y,z;-x,-y,z+1/2;-x+1/2,-y+1/2,z+1/2;-x,y,-z+1/2;-x+1/2,y+1/2,-z+1/2;x,-y,-z;" +
			"x+1/2,-y+1/2,-z;x+1/2,y+1/2,z"},
	{itNumber: 21, hallNumber: 119, hallSymbol: "C 2 2", shortHM: "C222", fullHM: "C 2 2 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z;-x,y,-z;-x+1/2,y+1/2,-z;x,-y,-z;" +
			"x+1/2,-y+1/2,-z;x+1/2,y+1/2,z"},
	{itNumber: 22, hallNumber: 122, hallSymbol: "F 2 2", shortHM: "F222", fullHM: "F 2 2 2",
		ops: "x,y,z;-x,-y,z;-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x,y,-z;" +
			"-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;-x+1/2,y+1/2,-z;x,-y,-z;x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;" +
			"x+1/2,-y+1/2,-z;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 23, hallNumber: 123, hallSymbol: "I 2 2", shortHM: "I222", fullHM: "I 2 2 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,-z;-x+1/2,y+1/2,-z+1/2;x,-y,-z;" +
			"x+1/2,-y+1/2,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 24, hallNumber: 124, hallSymbol: "I 2b 2c", shortHM: "I2_12_12_1", fullHM: "I 2_1 2_1 2_1",
		ops: "x,y,z;-x,-y+1/2,z;-x+1/2,-y,z+1/2;-x,y+1/2,-z+1/2;-x+1/2,y,-z;x,-y,-z+1/2;" +
			"x+1/2,-y+1/2,-z;x+1/2,y+1/2,z+1/2"},
	{itNumber: 25, hallNumber: 125, hallSymbol: "P 2 -2", shortHM: "Pmm2", fullHM: "P m m 2",
		ops: "x,y,z;-x,-y,z;-x,y,z;x,-y,z"},
	{itNumber: 26, hallNumber: 128, hallSymbol: "P 2c -2", shortHM: "Pmc2_1", fullHM: "P m c 2_1",
		ops: "x,y,z;-x,-y,z+1/2;-x,y,z;x,-y,z+1/2"},
	{itNumber: 27, hallNumber: 134, hallSymbol: "P 2 -2c", shortHM: "Pcc2", fullHM: "P c c 2",
		ops: "x,y,z;-x,-y,z;-x,y,z+1/2;x,-y,z+1/2"},
	{itNumber: 28, hallNumber: 137, hallSymbol: "P 2 -2a", shortHM: "Pma2", fullHM: "P m a 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,y,z;x+1/2,-y,z"},
	{itNumber: 29, hallNumber: 143, hallSymbol: "P 2c -2ac", shortHM: "Pca2_1", fullHM: "P c a 2_1",
		ops: "x,y,z;-x,-y,z+1/2;-x+1/2,y,z+1/2;x+1/2,-y,z"},
	{itNumber: 30, hallNumber: 149, hallSymbol: "P 2 -2bc", shortHM: "Pnc2", fullHM: "P n c 2",
		ops: "x,y,z;-x,-y,z;-x,y+1/2,z+1/2;x,-y+1/2,z+1/2"},
	{itNumber: 31, hallNumber: 155, hallSymbol: "P 2ac -2", shortHM: "Pmn2_1", fullHM: "P m n 2_1",
		ops: "x,y,z;-x+1/2,-y,z+1/2;-x,y,z;x+1/2,-y,z+1/2"},
	{itNumber: 32, hallNumber: 161, hallSymbol: "P 2 -2ab", shortHM: "Pba2", fullHM: "P b a 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,z;x+1/2,-y+1/2,z"},
	{itNumber: 33, hallNumber: 164, hallSymbol: "P 2c -2n", shortHM: "Pna2_1", fullHM: "P n a 2_1",
		ops: "x,y,z;-x,-y,z+1/2;-x+1/2,y+1/2,z+1/2;x+1/2,-y+1/2,z"},
	{itNumber: 34, hallNumber: 170, hallSymbol: "P 2 -2n", shortHM: "Pnn2", fullHM: "P n n 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,z+1/2;x+1/2,-y+1/2,z+1/2"},
	{itNumber: 35, hallNumber: 173, hallSymbol: "C 2 -2", shortHM: "Cmm2", fullHM: "C m m 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z;-x,y,z;-x+1/2,y+1/2,z;x,-y,z;" +
			"x+1/2,-y+1/2,z;x+1/2,y+1/2,z"},
	{itNumber: 36, hallNumber: 176, hallSymbol: "C 2c -2", shortHM: "Cmc2_1", fullHM: "C m c 2_1",
		ops: "x,y,z;-x,-y,z+1/2;-x+1/2,-y+1/2,z+1/2;-x,y,z;-x+1/2,y+1/2,z;x,-y,z+1/2;" +
			"x+1/2,-y+1/2,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 37, hallNumber: 182, hallSymbol: "C 2 -2c", shortHM: "Ccc2", fullHM: "C c c 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z;-x,y,z+1/2;-x+1/2,y+1/2,z+1/2;x,-y,z+1/2;" +
			"x+1/2,-y+1/2,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 38, hallNumber: 185, hallSymbol: "A 2 -2", shortHM: "Amm2", fullHM: "A m m 2",
		ops: "x,y,z;-x,-y,z;-x,-y+1/2,z+1/2;-x,y,z;-x,y+1/2,z+1/2;x,-y,z;" +
			"x,-y+1/2,z+1/2;x,y+1/2,z+1/2"},
	{itNumber: 39, hallNumber: 191, hallSymbol: "A 2 -2b", shortHM: "Aem2", fullHM: "A e m 2",
		ops: "x,y,z;-x,-y,z;-x,-y+1/2,z+1/2;-x,y,z+1/2;-x,y+1/2,z;x,-y,z+1/2;" +
			"x,-y+1/2,z;x,y+1/2,z+1/2"},
	{itNumber: 40, hallNumber: 197, hallSymbol: "A 2 -2a", shortHM: "Ama2", fullHM: "A m a 2",
		ops: "x,y,z;-x,-y,z;-x,-y+1/2,z+1/2;-x+1/2,y,z;-x+1/2,y+1/2,z+1/2;x+1/2,-y,z;" +
			"x+1/2,-y+1/2,z+1/2;x,y+1/2,z+1/2"},
	{itNumber: 41, hallNumber: 203, hallSymbol: "A 2 -2ab", shortHM: "Aea2", fullHM: "A e a 2",
		ops: "x,y,z;-x,-y,z;-x,-y+1/2,z+1/2;-x+1/2,y,z+1/2;-x+1/2,y+1/2,z;x+1/2,-y,z+1/2;" +
			"x+1/2,-y+1/2,z;x,y+1/2,z+1/2"},
	{itNumber: 42, hallNumber: 209, hallSymbol: "F 2 -2", shortHM: "Fmm2", fullHM: "F m m 2",
		ops: "x,y,z;-x,-y,z;-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x,y,z;" +
			"-x,y+1/2,z+1/2;-x+1/2,y,z+1/2;-x+1/2,y+1/2,z;x,-y,z;x,-y+1/2,z+1/2;x+1/2,-y,z+1/2;" +
			"x+1/2,-y+1/2,z;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 43, hallNumber: 212, hallSymbol: "F 2 -2d", shortHM: "Fdd2", fullHM: "F d d 2",
		ops: "x,y,z;-x,-y,z;-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x+1/4,y+1/4,z+1/4;" +
			"-x+1/4,y+3/4,z+3/4;-x+3/4,y+1/4,z+3/4;-x+3/4,y+3/4,z+1/4;x+1/4,-y+1/4,z+1/4;x+1/4,-y+3/4,z+3/4;x+3/4,-y+1/4,z+3/4;" +
			"x+3/4,-y+3/4,z+1/4;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 44, hallNumber: 215, hallSymbol: "I 2 -2", shortHM: "Imm2", fullHM: "I m m 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,z;-x+1/2,y+1/2,z+1/2;x,-y,z;" +
			"x+1/2,-y+1/2,z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 45, hallNumber: 218, hallSymbol: "I 2 -2c", shortHM: "Iba2", fullHM: "I b a 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,z+1/2;-x+1/2,y+1/2,z;x,-y,z+1/2;" +
			"x+1/2,-y+1/2,z;x+1/2,y+1/2,z+1/2"},
	{itNumber: 46, hallNumber: 221, hallSymbol: "I 2 -2a", shortHM: "Ima2", fullHM: "I m a 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y+1/2,z+1/2;-x+1/2,y,z;x,-y+1/2,z+1/2;" +
			"x+1/2,-y,z;x+1/2,y+1/2,z+1/2"},
	{itNumber: 47, hallNumber: 227, hallSymbol: "-P 2 2", shortHM: "Pmmm", fullHM: "P 2/m 2/m 2/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x,y,-z;-x,y,z;x,-y,-z;" +
			"x,-y,z;x,y,-z"},
	{itNumber: 48, hallNumber: 228, hallSymbol: "P 2 2 -1n", shortHM: "Pnnn", fullHM: "P 2/n 2/n 2/n",
		ops: "x,y,z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x,y,-z;-x+1/2,y+1/2,z+1/2;x,-y,-z;" +
			"x+1/2,-y+1/2,z+1/2;x+1/2,y+1/2,-z+1/2"},
	{itNumber: 49, hallNumber: 230, hallSymbol: "-P 2 2c", shortHM: "Pccm", fullHM: "P 2/c 2/c 2/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x,y,-z+1/2;-x,y,z+1/2;x,-y,-z+1/2;" +
			"x,-y,z+1/2;x,y,-z"},
	{itNumber: 50, hallNumber: 233, hallSymbol: "P 2 2 -1ab", shortHM: "Pban", fullHM: "P 2/b 2/a 2/n",
		ops: "x,y,z;-x+1/2,-y+1/2,-z;-x,-y,z;-x,y,-z;-x+1/2,y+1/2,z;x,-y,-z;" +
			"x+1/2,-y+1/2,z;x+1/2,y+1/2,-z"},
	{itNumber: 51, hallNumber: 239, hallSymbol: "-P 2a 2a", shortHM: "Pmma", fullHM: "P 2_1/m 2/m 2/a",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y,z;-x,y,-z;-x+1/2,y,z;x+1/2,-y,-z;" +
			"x,-y,z;x+1/2,y,-z"},
	{itNumber: 52, hallNumber: 245, hallSymbol: "-P 2a 2bc", shortHM: "Pnna", fullHM: "P 2/n 2_1/n 2/a",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y,z;-x+1/2,y+1/2,-z+1/2;-x,y+1/2,z+1/2;x,-y+1/2,-z+1/2;" +
			"x+1/2,-y+1/2,z+1/2;x+1/2,y,-z"},
	{itNumber: 53, hallNumber: 251, hallSymbol: "-P 2ac 2", shortHM: "Pmna", fullHM: "P 2/m 2/n 2_1/a",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y,z+1/2;-x+1/2,y,-z+1/2;-x,y,z;x,-y,-z;" +
			"x+1/2,-y,z+1/2;x+1/2,y,-z+1/2"},
	{itNumber: 54, hallNumber: 257, hallSymbol: "-P 2a 2ac", shortHM: "Pcca", fullHM: "P 2_1/c 2/c 2/a",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y,z;-x,y,-z+1/2;-x+1/2,y,z+1/2;x+1/2,-y,-z+1/2;" +
			"x,-y,z+1/2;x+1/2,y,-z"},
	{itNumber: 55, hallNumber: 263, hallSymbol: "-P 2 2ab", shortHM: "Pbam", fullHM: "P 2_1/b 2_1/a 2/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x+1/2,y+1/2,-z;-x+1/2,y+1/2,z;x+1/2,-y+1/2,-z;" +
			"x+1/2,-y+1/2,z;x,y,-z"},
	{itNumber: 56, hallNumber: 266, hallSymbol: "-P 2ab 2ac", shortHM: "Pccn", fullHM: "P 2_1/c 2_1/c 2/n",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,z;-x,y+1/2,-z+1/2;-x+1/2,y,z+1/2;x+1/2,-y,-z+1/2;" +
			"x,-y+1/2,z+1/2;x+1/2,y+1/2,-z"},
	{itNumber: 57, hallNumber: 269, hallSymbol: "-P 2c 2b", shortHM: "Pbcm", fullHM: "P 2/b 2_1/c 2_1/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z+1/2;-x,y+1/2,-z+1/2;-x,y+1/2,z;x,-y+1/2,-z;" +
			"x,-y+1/2,z+1/2;x,y,-z+1/2"},
	{itNumber: 58, hallNumber: 275, hallSymbol: "-P 2 2n", shortHM: "Pnnm", fullHM: "P 2_1/n 2_1/n 2/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x+1/2,y+1/2,-z+1/2;-x+1/2,y+1/2,z+1/2;x+1/2,-y+1/2,-z+1/2;" +
			"x+1/2,-y+1/2,z+1/2;x,y,-z"},
	{itNumber: 59, hallNumber: 278, hallSymbol: "P 2 2ab -1ab", shortHM: "Pmmn", fullHM: "P 2_1/m 2_1/m 2/n",
		ops: "x,y,z;-x+1/2,-y+1/2,-z;-x,-y,z;-x+1/2,y+1/2,-z;-x,y,z;x+1/2,-y+1/2,-z;" +
			"x,-y,z;x+1/2,y+1/2,-z"},
	{itNumber: 60, hallNumber: 284, hallSymbol: "-P 2n 2ab", shortHM: "Pbcn", fullHM: "P 2_1/b 2/c 2_1/n",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,z+1/2;-x,y,-z+1/2;-x+1/2,y+1/2,z;x+1/2,-y+1/2,-z;" +
			"x,-y,z+1/2;x+1/2,y+1/2,-z+1/2"},
	{itNumber: 61, hallNumber: 290, hallSymbol: "-P 2ac 2ab", shortHM: "Pbca", fullHM: "P 2_1/b 2_1/c 2_1/a",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y,z+1/2;-x,y+1/2,-z+1/2;-x+1/2,y+1/2,z;x+1/2,-y+1/2,-z;" +
			"x,-y+1/2,z+1/2;x+1/2,y,-z+1/2"},
	{itNumber: 62, hallNumber: 292, hallSymbol: "-P 2ac 2n", shortHM: "Pnma", fullHM: "P 2_1/n 2_1/m 2_1/a",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y,z+1/2;-x,y+1/2,-z;-x+1/2,y+1/2,z+1/2;x+1/2,-y+1/2,-z+1/2;" +
			"x,-y+1/2,z;x+1/2,y,-z+1/2"},
	{itNumber: 63, hallNumber: 298, hallSymbol: "-C 2c 2", shortHM: "Cmcm", fullHM: "C 2/m 2/c 2_1/m",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z;-x,-y,z+1/2;-x+1/2,-y+1/2,z+1/2;-x,y,-z+1/2;" +
			"-x+1/2,y+1/2,-z+1/2;-x,y,z;-x+1/2,y+1/2,z;x,-y,-z;x+1/2,-y+1/2,-z;x,-y,z+1/2;" +
			"x+1/2,-y+1/2,z+1/2;x,y,-z+1/2;x+1/2,y+1/2,-z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 64, hallNumber: 304, hallSymbol: "-C 2ac 2", shortHM: "Cmce", fullHM: "C 2/m 2/c 2_1/e",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z;-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x,y+1/2,-z+1/2;" +
			"-x+1/2,y,-z+1/2;-x,y,z;-x+1/2,y+1/2,z;x,-y,-z;x+1/2,-y+1/2,-z;x,-y+1/2,z+1/2;" +
			"x+1/2,-y,z+1/2;x,y+1/2,-z+1/2;x+1/2,y,-z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 65, hallNumber: 310, hallSymbol: "-C 2 2", shortHM: "Cmmm", fullHM: "C 2/m 2/m 2/m",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z;-x,-y,z;-x+1/2,-y+1/2,z;-x,y,-z;" +
			"-x+1/2,y+1/2,-z;-x,y,z;-x+1/2,y+1/2,z;x,-y,-z;x+1/2,-y+1/2,-z;x,-y,z;" +
			"x+1/2,-y+1/2,z;x,y,-z;x+1/2,y+1/2,-z;x+1/2,y+1/2,z"},
	{itNumber: 66, hallNumber: 313, hallSymbol: "-C 2 2c", shortHM: "Cccm", fullHM: "C 2/c 2/c 2/m",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z;-x,-y,z;-x+1/2,-y+1/2,z;-x,y,-z+1/2;" +
			"-x+1/2,y+1/2,-z+1/2;-x,y,z+1/2;-x+1/2,y+1/2,z+1/2;x,-y,-z+1/2;x+1/2,-y+1/2,-z+1/2;x,-y,z+1/2;" +
			"x+1/2,-y+1/2,z+1/2;x,y,-z;x+1/2,y+1/2,-z;x+1/2,y+1/2,z"},
	{itNumber: 67, hallNumber: 316, hallSymbol: "-C 2a 2", shortHM: "Cmme", fullHM: "C 2/m 2/m 2/e",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z;-x,-y+1/2,z;-x+1/2,-y,z;-x,y+1/2,-z;" +
			"-x+1/2,y,-z;-x,y,z;-x+1/2,y+1/2,z;x,-y,-z;x+1/2,-y+1/2,-z;x,-y+1/2,z;" +
			"x+1/2,-y,z;x,y+1/2,-z;x+1/2,y,-z;x+1/2,y+1/2,z"},
	{itNumber: 68, hallNumber: 322, hallSymbol: "C 2 2 -1ac", shortHM: "Ccce", fullHM: "C 2/c 2/c 2/e",
		ops: "x,y,z;-x,-y+1/2,-z+1/2;-x+1/2,-y,-z+1/2;-x,-y,z;-x+1/2,-y+1/2,z;-x,y,-z;" +
			"-x+1/2,y+1/2,-z;-x,y+1/2,z+1/2;-x+1/2,y,z+1/2;x,-y,-z;x+1/2,-y+1/2,-z;x,-y+1/2,z+1/2;" +
			"x+1/2,-y,z+1/2;x,y+1/2,-z+1/2;x+1/2,y,-z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 69, hallNumber: 334, hallSymbol: "-F 2 2", shortHM: "Fmmm", fullHM: "F 2/m 2/m 2/m",
		ops: "x,y,z;-x,-y,-z;-x,-y+1/2,-z+1/2;-x+1/2,-y,-z+1/2;-x+1/2,-y+1/2,-z;-x,-y,z;" +
			"-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x,y,-z;-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;" +
			"-x+1/2,y+1/2,-z;-x,y,z;-x,y+1/2,z+1/2;-x+1/2,y,z+1/2;-x+1/2,y+1/2,z;x,-y,-z;" +
			"x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;x+1/2,-y+1/2,-z;x,-y,z;x,-y+1/2,z+1/2;x+1/2,-y,z+1/2;" +
			"x+1/2,-y+1/2,z;x,y,-z;x,y+1/2,-z+1/2;x+1/2,y,-z+1/2;x+1/2,y+1/2,-z;x,y+1/2,z+1/2;" +
			"x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 70, hallNumber: 335, hallSymbol: "F 2 2 -1d", shortHM: "Fddd", fullHM: "F 2/d 2/d 2/d",
		ops: "x,y,z;-x+1/4,-y+1/4,-z+1/4;-x+1/4,-y+3/4,-z+3/4;-x+3/4,-y+1/4,-z+3/4;-x+3/4,-y+3/4,-z+1/4;-x,-y,z;" +
			"-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x,y,-z;-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;" +
			"-x+1/2,y+1/2,-z;-x+1/4,y+1/4,z+1/4;-x+1/4,y+3/4,z+3/4;-x+3/4,y+1/4,z+3/4;-x+3/4,y+3/4,z+1/4;x,-y,-z;" +
			"x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;x+1/2,-y+1/2,-z;x+1/4,-y+1/4,z+1/4;x+1/4,-y+3/4,z+3/4;x+3/4,-y+1/4,z+3/4;" +
			"x+3/4,-y+3/4,z+1/4;x+1/4,y+1/4,-z+1/4;x+1/4,y+3/4,-z+3/4;x+3/4,y+1/4,-z+3/4;x+3/4,y+3/4,-z+1/4;x,y+1/2,z+1/2;" +
			"x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 71, hallNumber: 337, hallSymbol: "-I 2 2", shortHM: "Immm", fullHM: "I 2/m 2/m 2/m",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,-z;" +
			"-x+1/2,y+1/2,-z+1/2;-x,y,z;-x+1/2,y+1/2,z+1/2;x,-y,-z;x+1/2,-y+1/2,-z+1/2;x,-y,z;" +
			"x+1/2,-y+1/2,z+1/2;x,y,-z;x+1/2,y+1/2,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 72, hallNumber: 338, hallSymbol: "-I 2 2c", shortHM: "Ibam", fullHM: "I 2/b 2/a 2/m",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,-z+1/2;" +
			"-x+1/2,y+1/2,-z;-x,y,z+1/2;-x+1/2,y+1/2,z;x,-y,-z+1/2;x+1/2,-y+1/2,-z;x,-y,z+1/2;" +
			"x+1/2,-y+1/2,z;x,y,-z;x+1/2,y+1/2,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 73, hallNumber: 341, hallSymbol: "-I 2b 2c", shortHM: "Ibca", fullHM: "I 2/b 2/c 2/a",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z+1/2;-x,-y+1/2,z;-x+1/2,-y,z+1/2;-x,y+1/2,-z+1/2;" +
			"-x+1/2,y,-z;-x,y,z+1/2;-x+1/2,y+1/2,z;x,-y,-z+1/2;x+1/2,-y+1/2,-z;x,-y+1/2,z+1/2;" +
			"x+1/2,-y,z;x,y+1/2,-z;x+1/2,y,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 74, hallNumber: 343, hallSymbol: "-I 2b 2", shortHM: "Imma", fullHM: "I 2/m 2/m 2/a",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z+1/2;-x,-y+1/2,z;-x+1/2,-y,z+1/2;-x,y+1/2,-z;" +
			"-x+1/2,y,-z+1/2;-x,y,z;-x+1/2,y+1/2,z+1/2;x,-y,-z;x+1/2,-y+1/2,-z+1/2;x,-y+1/2,z;" +
			"x+1/2,-y,z+1/2;x,y+1/2,-z;x+1/2,y,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 75, hallNumber: 349, hallSymbol: "P 4", shortHM: "P4", fullHM: "P 4",
		ops: "x,y,z;-x,-y,z;-y,x,z;y,-x,z"},
	{itNumber: 76, hallNumber: 350, hallSymbol: "P 4w", shortHM: "P4_1", fullHM: "P 4_1",
		ops: "x,y,z;-x,-y,z+1/2;-y,x,z+1/4;y,-x,z+3/4"},
	{itNumber: 77, hallNumber: 351, hallSymbol: "P 4c", shortHM: "P4_2", fullHM: "P 4_2",
		ops: "x,y,z;-x,-y,z;-y,x,z+1/2;y,-x,z+1/2"},
	{itNumber: 78, hallNumber: 352, hallSymbol: "P 4cw", shortHM: "P4_3", fullHM: "P 4_3",
		ops: "x,y,z;-x,-y,z+1/2;-y,x,z+3/4;y,-x,z+1/4"},
	{itNumber: 79, hallNumber: 353, hallSymbol: "I 4", shortHM: "I4", fullHM: "I 4",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-y,x,z;-y+1/2,x+1/2,z+1/2;y,-x,z;" +
			"y+1/2,-x+1/2,z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 80, hallNumber: 354, hallSymbol: "I 4bw", shortHM: "I4_1", fullHM: "I 4_1",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-y,x+1/2,z+1/4;-y+1/2,x,z+3/4;y,-x+1/2,z+1/4;" +
			"y+1/2,-x,z+3/4;x+1/2,y+1/2,z+1/2"},
	{itNumber: 81, hallNumber: 355, hallSymbol: "P -4", shortHM: "P-4", fullHM: "P -4",
		ops: "x,y,z;-x,-y,z;-y,x,-z;y,-x,-z"},
	{itNumber: 82, hallNumber: 356, hallSymbol: "I -4", shortHM: "I-4", fullHM: "I -4",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-y,x,-z;-y+1/2,x+1/2,-z+1/2;y,-x,-z;" +
			"y+1/2,-x+1/2,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 83, hallNumber: 357, hallSymbol: "-P 4", shortHM: "P4/m", fullHM: "P 4/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-y,x,-z;-y,x,z;y,-x,-z;" +
			"y,-x,z;x,y,-z"},
	{itNumber: 84, hallNumber: 358, hallSymbol: "-P 4c", shortHM: "P4_2/m", fullHM: "P 4_2/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-y,x,-z+1/2;-y,x,z+1/2;y,-x,-z+1/2;" +
			"y,-x,z+1/2;x,y,-z"},
	{itNumber: 85, hallNumber: 359, hallSymbol: "P 4ab -1ab", shortHM: "P4/n", fullHM: "P 4/n",
		ops: "x,y,z;-x+1/2,-y+1/2,-z;-x,-y,z;-y,x,-z;-y+1/2,x+1/2,z;y,-x,-z;" +
			"y+1/2,-x+1/2,z;x+1/2,y+1/2,-z"},
	{itNumber: 86, hallNumber: 361, hallSymbol: "P 4n -1n", shortHM: "P4_2/n", fullHM: "P 4_2/n",
		ops: "x,y,z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-y,x,-z;-y+1/2,x+1/2,z+1/2;y,-x,-z;" +
			"y+1/2,-x+1/2,z+1/2;x+1/2,y+1/2,-z+1/2"},
	{itNumber: 87, hallNumber: 363, hallSymbol: "-I 4", shortHM: "I4/m", fullHM: "I 4/m",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-y,x,-z;" +
			"-y+1/2,x+1/2,-z+1/2;-y,x,z;-y+1/2,x+1/2,z+1/2;y,-x,-z;y+1/2,-x+1/2,-z+1/2;y,-x,z;" +
			"y+1/2,-x+1/2,z+1/2;x,y,-z;x+1/2,y+1/2,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 88, hallNumber: 364, hallSymbol: "I 4bw -1bw", shortHM: "I4_1/a", fullHM: "I 4_1/a",
		ops: "x,y,z;-x,-y+1/2,-z+1/4;-x+1/2,-y,-z+3/4;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-y,x,-z;" +
			"-y+1/2,x+1/2,-z+1/2;-y,x+1/2,z+1/4;-y+1/2,x,z+3/4;y,-x,-z;y+1/2,-x+1/2,-z+1/2;y,-x+1/2,z+1/4;" +
			"y+1/2,-x,z+3/4;x,y+1/2,-z+1/4;x+1/2,y,-z+3/4;x+1/2,y+1/2,z+1/2"},
	{itNumber: 89, hallNumber: 366, hallSymbol: "P 4 2", shortHM: "P422", fullHM: "P 4 2 2",
		ops: "x,y,z;-x,-y,z;-x,y,-z;-y,-x,-z;-y,x,z;y,-x,z;" +
			"y,x,-z;x,-y,-z"},
	{itNumber: 90, hallNumber: 367, hallSymbol: "P 4ab 2ab", shortHM: "P42_12", fullHM: "P 4 2_1 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,-z;-y,-x,-z;-y+1/2,x+1/2,z;y+1/2,-x+1/2,z;" +
			"y,x,-z;x+1/2,-y+1/2,-z"},
	{itNumber: 91, hallNumber: 368, hallSymbol: "P 4w 2c", shortHM: "P4_122", fullHM: "P 4_1 2 2",
		ops: "x,y,z;-x,-y,z+1/2;-x,y,-z;-y,-x,-z+1/4;-y,x,z+1/4;y,-x,z+3/4;" +
			"y,x,-z+3/4;x,-y,-z+1/2"},
	{itNumber: 92, hallNumber: 369, hallSymbol: "P 4abw 2nw", shortHM: "P4_12_12", fullHM: "P 4_1 2_1 2",
		ops: "x,y,z;-x,-y,z+1/2;-x+1/2,y+1/2,-z+1/4;-y,-x,-z+1/2;-y+1/2,x+1/2,z+1/4;y+1/2,-x+1/2,z+3/4;" +
			"y,x,-z;x+1/2,-y+1/2,-z+3/4"},
	{itNumber: 93, hallNumber: 370, hallSymbol: "P 4c 2", shortHM: "P4_222", fullHM: "P 4_2 2 2",
		ops: "x,y,z;-x,-y,z;-x,y,-z;-y,-x,-z+1/2;-y,x,z+1/2;y,-x,z+1/2;" +
			"y,x,-z+1/2;x,-y,-z"},
	{itNumber: 94, hallNumber: 371, hallSymbol: "P 4n 2n", shortHM: "P4_22_12", fullHM: "P 4_2 2_1 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,-z+1/2;-y,-x,-z;-y+1/2,x+1/2,z+1/2;y+1/2,-x+1/2,z+1/2;" +
			"y,x,-z;x+1/2,-y+1/2,-z+1/2"},
	{itNumber: 95, hallNumber: 372, hallSymbol: "P 4cw 2c", shortHM: "P4_322", fullHM: "P 4_3 2 2",
		ops: "x,y,z;-x,-y,z+1/2;-x,y,-z;-y,-x,-z+3/4;-y,x,z+3/4;y,-x,z+1/4;" +
			"y,x,-z+1/4;x,-y,-z+1/2"},
	{itNumber: 96, hallNumber: 373, hallSymbol: "P 4nw 2abw", shortHM: "P4_32_12", fullHM: "P 4_3 2_1 2",
		ops: "x,y,z;-x,-y,z+1/2;-x+1/2,y+1/2,-z+3/4;-y,-x,-z+1/2;-y+1/2,x+1/2,z+3/4;y+1/2,-x+1/2,z+1/4;" +
			"y,x,-z;x+1/2,-y+1/2,-z+1/4"},
	{itNumber: 97, hallNumber: 374, hallSymbol: "I 4 2", shortHM: "I422", fullHM: "I 4 2 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,-z;-x+1/2,y+1/2,-z+1/2;-y,-x,-z;" +
			"-y+1/2,-x+1/2,-z+1/2;-y,x,z;-y+1/2,x+1/2,z+1/2;y,-x,z;y+1/2,-x+1/2,z+1/2;y,x,-z;" +
			"y+1/2,x+1/2,-z+1/2;x,-y,-z;x+1/2,-y+1/2,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 98, hallNumber: 375, hallSymbol: "I 4bw 2bw", shortHM: "I4_122", fullHM: "I 4_1 2 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y+1/2,-z+1/4;-x+1/2,y,-z+3/4;-y,-x,-z;" +
			"-y+1/2,-x+1/2,-z+1/2;-y,x+1/2,z+1/4;-y+1/2,x,z+3/4;y,-x+1/2,z+1/4;y+1/2,-x,z+3/4;y,x,-z;" +
			"y+1/2,x+1/2,-z+1/2;x,-y+1/2,-z+1/4;x+1/2,-y,-z+3/4;x+1/2,y+1/2,z+1/2"},
	{itNumber: 99, hallNumber: 376, hallSymbol: "P 4 -2", shortHM: "P4mm", fullHM: "P 4 m m",
		ops: "x,y,z;-x,-y,z;-x,y,z;-y,-x,z;-y,x,z;y,-x,z;" +
			"y,x,z;x,-y,z"},
	{itNumber: 100, hallNumber: 377, hallSymbol: "P 4 -2ab", shortHM: "P4bm", fullHM: "P 4 b m",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,z;-y+1/2,-x+1/2,z;-y,x,z;y,-x,z;" +
			"y+1/2,x+1/2,z;x+1/2,-y+1/2,z"},
	{itNumber: 101, hallNumber: 378, hallSymbol: "P 4c -2c", shortHM: "P4_2cm", fullHM: "P 4_2 c m",
		ops: "x,y,z;-x,-y,z;-x,y,z+1/2;-y,-x,z;-y,x,z+1/2;y,-x,z+1/2;" +
			"y,x,z;x,-y,z+1/2"},
	{itNumber: 102, hallNumber: 379, hallSymbol: "P 4n -2n", shortHM: "P4_2nm", fullHM: "P 4_2 n m",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,z+1/2;-y,-x,z;-y+1/2,x+1/2,z+1/2;y+1/2,-x+1/2,z+1/2;" +
			"y,x,z;x+1/2,-y+1/2,z+1/2"},
	{itNumber: 103, hallNumber: 380, hallSymbol: "P 4 -2c", shortHM: "P4cc", fullHM: "P 4 c c",
		ops: "x,y,z;-x,-y,z;-x,y,z+1/2;-y,-x,z+1/2;-y,x,z;y,-x,z;" +
			"y,x,z+1/2;x,-y,z+1/2"},
	{itNumber: 104, hallNumber: 381, hallSymbol: "P 4 -2n", shortHM: "P4nc", fullHM: "P 4 n c",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,z+1/2;-y+1/2,-x+1/2,z+1/2;-y,x,z;y,-x,z;" +
			"y+1/2,x+1/2,z+1/2;x+1/2,-y+1/2,z+1/2"},
	{itNumber: 105, hallNumber: 382, hallSymbol: "P 4c -2", shortHM: "P4_2mc", fullHM: "P 4_2 m c",
		ops: "x,y,z;-x,-y,z;-x,y,z;-y,-x,z+1/2;-y,x,z+1/2;y,-x,z+1/2;" +
			"y,x,z+1/2;x,-y,z"},
	{itNumber: 106, hallNumber: 383, hallSymbol: "P 4c -2ab", shortHM: "P4_2bc", fullHM: "P 4_2 b c",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,z;-y+1/2,-x+1/2,z+1/2;-y,x,z+1/2;y,-x,z+1/2;" +
			"y+1/2,x+1/2,z+1/2;x+1/2,-y+1/2,z"},
	{itNumber: 107, hallNumber: 384, hallSymbol: "I 4 -2", shortHM: "I4mm", fullHM: "I 4 m m",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,z;-x+1/2,y+1/2,z+1/2;-y,-x,z;" +
			"-y+1/2,-x+1/2,z+1/2;-y,x,z;-y+1/2,x+1/2,z+1/2;y,-x,z;y+1/2,-x+1/2,z+1/2;y,x,z;" +
			"y+1/2,x+1/2,z+1/2;x,-y,z;x+1/2,-y+1/2,z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 108, hallNumber: 385, hallSymbol: "I 4 -2c", shortHM: "I4cm", fullHM: "I 4 c m",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,z+1/2;-x+1/2,y+1/2,z;-y,-x,z+1/2;" +
			"-y+1/2,-x+1/2,z;-y,x,z;-y+1/2,x+1/2,z+1/2;y,-x,z;y+1/2,-x+1/2,z+1/2;y,x,z+1/2;" +
			"y+1/2,x+1/2,z;x,-y,z+1/2;x+1/2,-y+1/2,z;x+1/2,y+1/2,z+1/2"},
	{itNumber: 109, hallNumber: 386, hallSymbol: "I 4bw -2", shortHM: "I4_1md", fullHM: "I 4_1 m d",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,z;-x+1/2,y+1/2,z+1/2;-y,-x+1/2,z+1/4;" +
			"-y+1/2,-x,z+3/4;-y,x+1/2,z+1/4;-y+1/2,x,z+3/4;y,-x+1/2,z+1/4;y+1/2,-x,z+3/4;y,x+1/2,z+1/4;" +
			"y+1/2,x,z+3/4;x,-y,z;x+1/2,-y+1/2,z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 110, hallNumber: 387, hallSymbol: "I 4bw -2c", shortHM: "I4_1cd", fullHM: "I 4_1 c d",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,z+1/2;-x+1/2,y+1/2,z;-y,-x+1/2,z+3/4;" +
			"-y+1/2,-x,z+1/4;-y,x+1/2,z+1/4;-y+1/2,x,z+3/4;y,-x+1/2,z+1/4;y+1/2,-x,z+3/4;y,x+1/2,z+3/4;" +
			"y+1/2,x,z+1/4;x,-y,z+1/2;x+1/2,-y+1/2,z;x+1/2,y+1/2,z+1/2"},
	{itNumber: 111, hallNumber: 388, hallSymbol: "P -4 2", shortHM: "P-42m", fullHM: "P -4 2 m",
		ops: "x,y,z;-x,-y,z;-x,y,-z;-y,-x,z;-y,x,-z;y,-x,-z;" +
			"y,x,z;x,-y,-z"},
	{itNumber: 112, hallNumber: 389, hallSymbol: "P -4 2c", shortHM: "P-42c", fullHM: "P -4 2 c",
		ops: "x,y,z;-x,-y,z;-x,y,-z+1/2;-y,-x,z+1/2;-y,x,-z;y,-x,-z;" +
			"y,x,z+1/2;x,-y,-z+1/2"},
	{itNumber: 113, hallNumber: 390, hallSymbol: "P -4 2ab", shortHM: "P-42_1m", fullHM: "P -4 2_1 m",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,-z;-y+1/2,-x+1/2,z;-y,x,-z;y,-x,-z;" +
			"y+1/2,x+1/2,z;x+1/2,-y+1/2,-z"},
	{itNumber: 114, hallNumber: 391, hallSymbol: "P -4 2n", shortHM: "P-42_1c", fullHM: "P -4 2_1 c",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,-z+1/2;-y+1/2,-x+1/2,z+1/2;-y,x,-z;y,-x,-z;" +
			"y+1/2,x+1/2,z+1/2;x+1/2,-y+1/2,-z+1/2"},
	{itNumber: 115, hallNumber: 392, hallSymbol: "P -4 -2", shortHM: "P-4m2", fullHM: "P -4 m 2",
		ops: "x,y,z;-x,-y,z;-x,y,z;-y,-x,-z;-y,x,-z;y,-x,-z;" +
			"y,x,-z;x,-y,z"},
	{itNumber: 116, hallNumber: 393, hallSymbol: "P -4 -2c", shortHM: "P-4c2", fullHM: "P -4 c 2",
		ops: "x,y,z;-x,-y,z;-x,y,z+1/2;-y,-x,-z+1/2;-y,x,-z;y,-x,-z;" +
			"y,x,-z+1/2;x,-y,z+1/2"},
	{itNumber: 117, hallNumber: 394, hallSymbol: "P -4 -2ab", shortHM: "P-4b2", fullHM: "P -4 b 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,z;-y+1/2,-x+1/2,-z;-y,x,-z;y,-x,-z;" +
			"y+1/2,x+1/2,-z;x+1/2,-y+1/2,z"},
	{itNumber: 118, hallNumber: 395, hallSymbol: "P -4 -2n", shortHM: "P-4n2", fullHM: "P -4 n 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,y+1/2,z+1/2;-y+1/2,-x+1/2,-z+1/2;-y,x,-z;y,-x,-z;" +
			"y+1/2,x+1/2,-z+1/2;x+1/2,-y+1/2,z+1/2"},
	{itNumber: 119, hallNumber: 396, hallSymbol: "I -4 -2", shortHM: "I-4m2", fullHM: "I -4 m 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,z;-x+1/2,y+1/2,z+1/2;-y,-x,-z;" +
			"-y+1/2,-x+1/2,-z+1/2;-y,x,-z;-y+1/2,x+1/2,-z+1/2;y,-x,-z;y+1/2,-x+1/2,-z+1/2;y,x,-z;" +
			"y+1/2,x+1/2,-z+1/2;x,-y,z;x+1/2,-y+1/2,z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 120, hallNumber: 397, hallSymbol: "I -4 -2c", shortHM: "I-4c2", fullHM: "I -4 c 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,z+1/2;-x+1/2,y+1/2,z;-y,-x,-z+1/2;" +
			"-y+1/2,-x+1/2,-z;-y,x,-z;-y+1/2,x+1/2,-z+1/2;y,-x,-z;y+1/2,-x+1/2,-z+1/2;y,x,-z+1/2;" +
			"y+1/2,x+1/2,-z;x,-y,z+1/2;x+1/2,-y+1/2,z;x+1/2,y+1/2,z+1/2"},
	{itNumber: 121, hallNumber: 398, hallSymbol: "I -4 2", shortHM: "I-42m", fullHM: "I -4 2 m",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,-z;-x+1/2,y+1/2,-z+1/2;-y,-x,z;" +
			"-y+1/2,-x+1/2,z+1/2;-y,x,-z;-y+1/2,x+1/2,-z+1/2;y,-x,-z;y+1/2,-x+1/2,-z+1/2;y,x,z;" +
			"y+1/2,x+1/2,z+1/2;x,-y,-z;x+1/2,-y+1/2,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 122, hallNumber: 399, hallSymbol: "I -4 2bw", shortHM: "I-42d", fullHM: "I -4 2 d",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y+1/2,-z+1/4;-x+1/2,y,-z+3/4;-y,-x+1/2,z+1/4;" +
			"-y+1/2,-x,z+3/4;-y,x,-z;-y+1/2,x+1/2,-z+1/2;y,-x,-z;y+1/2,-x+1/2,-z+1/2;y,x+1/2,z+1/4;" +
			"y+1/2,x,z+3/4;x,-y+1/2,-z+1/4;x+1/2,-y,-z+3/4;x+1/2,y+1/2,z+1/2"},
	{itNumber: 123, hallNumber: 400, hallSymbol: "-P 4 2", shortHM: "P4/mmm", fullHM: "P 4/m 2/m 2/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x,y,-z;-x,y,z;-y,-x,-z;" +
			"-y,-x,z;-y,x,-z;-y,x,z;y,-x,-z;y,-x,z;y,x,-z;" +
			"y,x,z;x,-y,-z;x,-y,z;x,y,-z"},
	{itNumber: 124, hallNumber: 401, hallSymbol: "-P 4 2c", shortHM: "P4/mcc", fullHM: "P 4/m 2/c 2/c",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x,y,-z+1/2;-x,y,z+1/2;-y,-x,-z+1/2;" +
			"-y,-x,z+1/2;-y,x,-z;-y,x,z;y,-x,-z;y,-x,z;y,x,-z+1/2;" +
			"y,x,z+1/2;x,-y,-z+1/2;x,-y,z+1/2;x,y,-z"},
	{itNumber: 125, hallNumber: 402, hallSymbol: "P 4 2 -1ab", shortHM: "P4/nbm", fullHM: "P 4/n 2/b 2/m",
		ops: "x,y,z;-x+1/2,-y+1/2,-z;-x,-y,z;-x,y,-z;-x+1/2,y+1/2,z;-y,-x,-z;" +
			"-y+1/2,-x+1/2,z;-y+1/2,x+1/2,-z;-y,x,z;y+1/2,-x+1/2,-z;y,-x,z;y,x,-z;" +
			"y+1/2,x+1/2,z;x,-y,-z;x+1/2,-y+1/2,z;x+1/2,y+1/2,-z"},
	{itNumber: 126, hallNumber: 404, hallSymbol: "P 4 2 -1n", shortHM: "P4/nnc", fullHM: "P 4/n 2/n 2/c",
		ops: "x,y,z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x,y,-z;-x+1/2,y+1/2,z+1/2;-y,-x,-z;" +
			"-y+1/2,-x+1/2,z+1/2;-y+1/2,x+1/2,-z+1/2;-y,x,z;y+1/2,-x+1/2,-z+1/2;y,-x,z;y,x,-z;" +
			"y+1/2,x+1/2,z+1/2;x,-y,-z;x+1/2,-y+1/2,z+1/2;x+1/2,y+1/2,-z+1/2"},
	{itNumber: 127, hallNumber: 406, hallSymbol: "-P 4 2ab", shortHM: "P4/mbm", fullHM: "P 4/m 2_1/b m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x+1/2,y+1/2,-z;-x+1/2,y+1/2,z;-y+1/2,-x+1/2,-z;" +
			"-y+1/2,-x+1/2,z;-y,x,-z;-y,x,z;y,-x,-z;y,-x,z;y+1/2,x+1/2,-z;" +
			"y+1/2,x+1/2,z;x+1/2,-y+1/2,-z;x+1/2,-y+1/2,z;x,y,-z"},
	{itNumber: 128, hallNumber: 407, hallSymbol: "-P 4 2n", shortHM: "P4/mnc", fullHM: "P 4/m 2_1/n c",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x+1/2,y+1/2,-z+1/2;-x+1/2,y+1/2,z+1/2;-y+1/2,-x+1/2,-z+1/2;" +
			"-y+1/2,-x+1/2,z+1/2;-y,x,-z;-y,x,z;y,-x,-z;y,-x,z;y+1/2,x+1/2,-z+1/2;" +
			"y+1/2,x+1/2,z+1/2;x+1/2,-y+1/2,-z+1/2;x+1/2,-y+1/2,z+1/2;x,y,-z"},
	{itNumber: 129, hallNumber: 408, hallSymbol: "P 4ab 2ab -1ab", shortHM: "P4/nmm", fullHM: "P 4/n 2_1/m m",
		ops: "x,y,z;-x+1/2,-y+1/2,-z;-x,-y,z;-x+1/2,y+1/2,-z;-x,y,z;-y,-x,-z;" +
			"-y+1/2,-x+1/2,z;-y,x,-z;-y+1/2,x+1/2,z;y,-x,-z;y+1/2,-x+1/2,z;y,x,-z;" +
			"y+1/2,x+1/2,z;x+1/2,-y+1/2,-z;x,-y,z;x+1/2,y+1/2,-z"},
	{itNumber: 130, hallNumber: 410, hallSymbol: "P 4ab 2n -1ab", shortHM: "P4/ncc", fullHM: "P 4/n 2_1/c c",
		ops: "x,y,z;-x+1/2,-y+1/2,-z;-x,-y,z;-x+1/2,y+1/2,-z+1/2;-x,y,z+1/2;-y,-x,-z+1/2;" +
			"-y+1/2,-x+1/2,z+1/2;-y,x,-z;-y+1/2,x+1/2,z;y,-x,-z;y+1/2,-x+1/2,z;y,x,-z+1/2;" +
			"y+1/2,x+1/2,z+1/2;x+1/2,-y+1/2,-z+1/2;x,-y,z+1/2;x+1/2,y+1/2,-z"},
	{itNumber: 131, hallNumber: 412, hallSymbol: "-P 4c 2", shortHM: "P4_2/mmc", fullHM: "P 4_2/m 2/m 2/c",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x,y,-z;-x,y,z;-y,-x,-z+1/2;" +
			"-y,-x,z+1/2;-y,x,-z+1/2;-y,x,z+1/2;y,-x,-z+1/2;y,-x,z+1/2;y,x,-z+1/2;" +
			"y,x,z+1/2;x,-y,-z;x,-y,z;x,y,-z"},
	{itNumber: 132, hallNumber: 413, hallSymbol: "-P 4c 2c", shortHM: "P4_2/mcm", fullHM: "P 4_2/m 2/c 2/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x,y,-z+1/2;-x,y,z+1/2;-y,-x,-z;" +
			"-y,-x,z;-y,x,-z+1/2;-y,x,z+1/2;y,-x,-z+1/2;y,-x,z+1/2;y,x,-z;" +
			"y,x,z;x,-y,-z+1/2;x,-y,z+1/2;x,y,-z"},
	{itNumber: 133, hallNumber: 414, hallSymbol: "P 4n 2c -1n", shortHM: "P4_2/nbc", fullHM: "P 4_2/n 2/b 2/c",
		ops: "x,y,z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x,y,-z+1/2;-x+1/2,y+1/2,z;-y+1/2,-x+1/2,-z;" +
			"-y,-x,z+1/2;-y,x,-z;-y+1/2,x+1/2,z+1/2;y,-x,-z;y+1/2,-x+1/2,z+1/2;y+1/2,x+1/2,-z;" +
			"y,x,z+1/2;x,-y,-z+1/2;x+1/2,-y+1/2,z;x+1/2,y+1/2,-z+1/2"},
	{itNumber: 134, hallNumber: 416, hallSymbol: "P 4n 2 -1n", shortHM: "P4_2/nnm", fullHM: "P 4_2/n 2/n 2/m",
		ops: "x,y,z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x,y,-z;-x+1/2,y+1/2,z+1/2;-y+1/2,-x+1/2,-z+1/2;" +
			"-y,-x,z;-y,x,-z;-y+1/2,x+1/2,z+1/2;y,-x,-z;y+1/2,-x+1/2,z+1/2;y+1/2,x+1/2,-z+1/2;" +
			"y,x,z;x,-y,-z;x+1/2,-y+1/2,z+1/2;x+1/2,y+1/2,-z+1/2"},
	{itNumber: 135, hallNumber: 418, hallSymbol: "-P 4c 2ab", shortHM: "P4_2/mbc", fullHM: "P 4_2/m 2_1/b 2/c",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x+1/2,y+1/2,-z;-x+1/2,y+1/2,z;-y+1/2,-x+1/2,-z+1/2;" +
			"-y+1/2,-x+1/2,z+1/2;-y,x,-z+1/2;-y,x,z+1/2;y,-x,-z+1/2;y,-x,z+1/2;y+1/2,x+1/2,-z+1/2;" +
			"y+1/2,x+1/2,z+1/2;x+1/2,-y+1/2,-z;x+1/2,-y+1/2,z;x,y,-z"},
	{itNumber: 136, hallNumber: 419, hallSymbol: "-P 4n 2n", shortHM: "P4_2/mnm", fullHM: "P 4_2/m 2_1/n 2/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x+1/2,y+1/2,-z+1/2;-x+1/2,y+1/2,z+1/2;-y,-x,-z;" +
			"-y,-x,z;-y+1/2,x+1/2,-z+1/2;-y+1/2,x+1/2,z+1/2;y+1/2,-x+1/2,-z+1/2;y+1/2,-x+1/2,z+1/2;y,x,-z;" +
			"y,x,z;x+1/2,-y+1/2,-z+1/2;x+1/2,-y+1/2,z+1/2;x,y,-z"},
	{itNumber: 137, hallNumber: 420, hallSymbol: "P 4n 2n -1n", shortHM: "P4_2/nmc", fullHM: "P 4_2/n 2_1/m 2/c",
		ops: "x,y,z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x+1/2,y+1/2,-z+1/2;-x,y,z;-y,-x,-z;" +
			"-y+1/2,-x+1/2,z+1/2;-y,x,-z;-y+1/2,x+1/2,z+1/2;y,-x,-z;y+1/2,-x+1/2,z+1/2;y,x,-z;" +
			"y+1/2,x+1/2,z+1/2;x+1/2,-y+1/2,-z+1/2;x,-y,z;x+1/2,y+1/2,-z+1/2"},
	{itNumber: 138, hallNumber: 422, hallSymbol: "P 4n 2ab -1n", shortHM: "P4_2/ncm", fullHM: "P 4_2/n 2_1/c 2/m",
		ops: "x,y,z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x+1/2,y+1/2,-z;-x,y,z+1/2;-y,-x,-z+1/2;" +
			"-y+1/2,-x+1/2,z;-y,x,-z;-y+1/2,x+1/2,z+1/2;y,-x,-z;y+1/2,-x+1/2,z+1/2;y,x,-z+1/2;" +
			"y+1/2,x+1/2,z;x+1/2,-y+1/2,-z;x,-y,z+1/2;x+1/2,y+1/2,-z+1/2"},
	{itNumber: 139, hallNumber: 424, hallSymbol: "-I 4 2", shortHM: "I4/mmm", fullHM: "I 4/m 2/m 2/m",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,-z;" +
			"-x+1/2,y+1/2,-z+1/2;-x,y,z;-x+1/2,y+1/2,z+1/2;-y,-x,-z;-y+1/2,-x+1/2,-z+1/2;-y,-x,z;" +
			"-y+1/2,-x+1/2,z+1/2;-y,x,-z;-y+1/2,x+1/2,-z+1/2;-y,x,z;-y+1/2,x+1/2,z+1/2;y,-x,-z;" +
			"y+1/2,-x+1/2,-z+1/2;y,-x,z;y+1/2,-x+1/2,z+1/2;y,x,-z;y+1/2,x+1/2,-z+1/2;y,x,z;" +
			"y+1/2,x+1/2,z+1/2;x,-y,-z;x+1/2,-y+1/2,-z+1/2;x,-y,z;x+1/2,-y+1/2,z+1/2;x,y,-z;" +
			"x+1/2,y+1/2,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 140, hallNumber: 425, hallSymbol: "-I 4 2c", shortHM: "I4/mcm", fullHM: "I 4/m 2/c 2/m",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,-z+1/2;" +
			"-x+1/2,y+1/2,-z;-x,y,z+1/2;-x+1/2,y+1/2,z;-y,-x,-z+1/2;-y+1/2,-x+1/2,-z;-y,-x,z+1/2;" +
			"-y+1/2,-x+1/2,z;-y,x,-z;-y+1/2,x+1/2,-z+1/2;-y,x,z;-y+1/2,x+1/2,z+1/2;y,-x,-z;" +
			"y+1/2,-x+1/2,-z+1/2;y,-x,z;y+1/2,-x+1/2,z+1/2;y,x,-z+1/2;y+1/2,x+1/2,-z;y,x,z+1/2;" +
			"y+1/2,x+1/2,z;x,-y,-z+1/2;x+1/2,-y+1/2,-z;x,-y,z+1/2;x+1/2,-y+1/2,z;x,y,-z;" +
			"x+1/2,y+1/2,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 141, hallNumber: 426, hallSymbol: "I 4bw 2bw -1bw", shortHM: "I4_1/amd", fullHM: "I 4_1/a 2/m 2/d",
		ops: "x,y,z;-x,-y+1/2,-z+1/4;-x+1/2,-y,-z+3/4;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y+1/2,-z+1/4;" +
			"-x+1/2,y,-z+3/4;-x,y,z;-x+1/2,y+1/2,z+1/2;-y,-x,-z;-y+1/2,-x+1/2,-z+1/2;-y,-x+1/2,z+1/4;" +
			"-y+1/2,-x,z+3/4;-y,x,-z;-y+1/2,x+1/2,-z+1/2;-y,x+1/2,z+1/4;-y+1/2,x,z+3/4;y,-x,-z;" +
			"y+1/2,-x+1/2,-z+1/2;y,-x+1/2,z+1/4;y+1/2,-x,z+3/4;y,x,-z;y+1/2,x+1/2,-z+1/2;y,x+1/2,z+1/4;" +
			"y+1/2,x,z+3/4;x,-y+1/2,-z+1/4;x+1/2,-y,-z+3/4;x,-y,z;x+1/2,-y+1/2,z+1/2;x,y+1/2,-z+1/4;" +
			"x+1/2,y,-z+3/4;x+1/2,y+1/2,z+1/2"},
	{itNumber: 142, hallNumber: 428, hallSymbol: "I 4bw 2aw -1bw", shortHM: "I4_1/acd", fullHM: "I 4_1/a 2/c 2/d",
		ops: "x,y,z;-x,-y+1/2,-z+1/4;-x+1/2,-y,-z+3/4;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y+1/2,-z+3/4;" +
			"-x+1/2,y,-z+1/4;-x,y,z+1/2;-x+1/2,y+1/2,z;-y,-x,-z+1/2;-y+1/2,-x+1/2,-z;-y,-x+1/2,z+3/4;" +
			"-y+1/2,-x,z+1/4;-y,x,-z;-y+1/2,x+1/2,-z+1/2;-y,x+1/2,z+1/4;-y+1/2,x,z+3/4;y,-x,-z;" +
			"y+1/2,-x+1/2,-z+1/2;y,-x+1/2,z+1/4;y+1/2,-x,z+3/4;y,x,-z+1/2;y+1/2,x+1/2,-z;y,x+1/2,z+3/4;" +
			"y+1/2,x,z+1/4;x,-y+1/2,-z+3/4;x+1/2,-y,-z+1/4;x,-y,z+1/2;x+1/2,-y+1/2,z;x,y+1/2,-z+1/4;" +
			"x+1/2,y,-z+3/4;x+1/2,y+1/2,z+1/2"},
	{itNumber: 143, hallNumber: 430, hallSymbol: "P 3", shortHM: "P3", fullHM: "P 3",
		ops: "x,y,z;-x+y,-x,z;-y,x-y,z"},
	{itNumber: 144, hallNumber: 431, hallSymbol: "P 31", shortHM: "P3_1", fullHM: "P 3_1",
		ops: "x,y,z;-x+y,-x,z+2/3;-y,x-y,z+1/3"},
	{itNumber: 145, hallNumber: 432, hallSymbol: "P 32", shortHM: "P3_2", fullHM: "P 3_2",
		ops: "x,y,z;-x+y,-x,z+1/3;-y,x-y,z+2/3"},
	{itNumber: 146, hallNumber: 433, hallSymbol: "R 3", shortHM: "R3", fullHM: "R 3",
		ops: "x,y,z;-x+y,-x,z;-x+y+1/3,-x+2/3,z+2/3;-x+y+2/3,-x+1/3,z+1/3;-y,x-y,z;-y+1/3,x-y+2/3,z+2/3;" +
			"-y+2/3,x-y+1/3,z+1/3;x+1/3,y+2/3,z+2/3;x+2/3,y+1/3,z+1/3"},
	{itNumber: 147, hallNumber: 435, hallSymbol: "-P 3", shortHM: "P-3", fullHM: "P -3",
		ops: "x,y,z;-x,-y,-z;-x+y,-x,z;-y,x-y,z;y,-x+y,-z;x-y,x,-z"},
	{itNumber: 148, hallNumber: 436, hallSymbol: "-R 3", shortHM: "R-3", fullHM: "R -3",
		ops: "x,y,z;-x,-y,-z;-x+1/3,-y+2/3,-z+2/3;-x+2/3,-y+1/3,-z+1/3;-x+y,-x,z;-x+y+1/3,-x+2/3,z+2/3;" +
			"-x+y+2/3,-x+1/3,z+1/3;-y,x-y,z;-y+1/3,x-y+2/3,z+2/3;-y+2/3,x-y+1/3,z+1/3;y,-x+y,-z;y+1/3,-x+y+2/3,-z+2/3;" +
			"y+2/3,-x+y+1/3,-z+1/3;x-y,x,-z;x-y+1/3,x+2/3,-z+2/3;x-y+2/3,x+1/3,-z+1/3;x+1/3,y+2/3,z+2/3;x+2/3,y+1/3,z+1/3"},
	{itNumber: 149, hallNumber: 438, hallSymbol: "P 3 2", shortHM: "P312", fullHM: "P 3 1 2",
		ops: "x,y,z;-x+y,-x,z;-x+y,y,-z;-y,-x,-z;-y,x-y,z;x,x-y,-z"},
	{itNumber: 150, hallNumber: 439, hallSymbol: "P 3 2\"", shortHM: "P321", fullHM: "P 3 2 1",
		ops: "x,y,z;-x,-x+y,-z;-x+y,-x,z;-y,x-y,z;y,x,-z;x-y,-y,-z"},
	{itNumber: 151, hallNumber: 440, hallSymbol: "P 31 2 (0 0 4)", shortHM: "P3_112", fullHM: "P 3_1 1 2",
		ops: "x,y,z;-x+y,-x,z+2/3;-x+y,y,-z+1/3;-y,-x,-z+2/3;-y,x-y,z+1/3;x,x-y,-z"},
	{itNumber: 152, hallNumber: 441, hallSymbol: "P 31 2\"", shortHM: "P3_121", fullHM: "P 3_1 2 1",
		ops: "x,y,z;-x,-x+y,-z+1/3;-x+y,-x,z+2/3;-y,x-y,z+1/3;y,x,-z;x-y,-y,-z+2/3"},
	{itNumber: 153, hallNumber: 442, hallSymbol: "P 32 2 (0 0 2)", shortHM: "P3_212", fullHM: "P 3_2 1 2",
		ops: "x,y,z;-x+y,-x,z+1/3;-x+y,y,-z+2/3;-y,-x,-z+1/3;-y,x-y,z+2/3;x,x-y,-z"},
	{itNumber: 154, hallNumber: 443, hallSymbol: "P 32 2\"", shortHM: "P3_221", fullHM: "P 3_2 2 1",
		ops: "x,y,z;-x,-x+y,-z+2/3;-x+y,-x,z+1/3;-y,x-y,z+2/3;y,x,-z;x-y,-y,-z+1/3"},
	{itNumber: 155, hallNumber: 444, hallSymbol: "R 3 2\"", shortHM: "R32", fullHM: "R 3 2",
		ops: "x,y,z;-x,-x+y,-z;-x+1/3,-x+y+2/3,-z+2/3;-x+2/3,-x+y+1/3,-z+1/3;-x+y,-x,z;-x+y+1/3,-x+2/3,z+2/3;" +
			"-x+y+2/3,-x+1/3,z+1/3;-y,x-y,z;-y+1/3,x-y+2/3,z+2/3;-y+2/3,x-y+1/3,z+1/3;y,x,-z;y+1/3,x+2/3,-z+2/3;" +
			"y+2/3,x+1/3,-z+1/3;x-y,-y,-z;x-y+1/3,-y+2/3,-z+2/3;x-y+2/3,-y+1/3,-z+1/3;x+1/3,y+2/3,z+2/3;x+2/3,y+1/3,z+1/3"},
	{itNumber: 156, hallNumber: 446, hallSymbol: "P 3 -2\"", shortHM: "P3m1", fullHM: "P 3 m 1",
		ops: "x,y,z;-x+y,-x,z;-x+y,y,z;-y,-x,z;-y,x-y,z;x,x-y,z"},
	{itNumber: 157, hallNumber: 447, hallSymbol: "P 3 -2", shortHM: "P31m", fullHM: "P 3 1 m",
		ops: "x,y,z;-x,-x+y,z;-x+y,-x,z;-y,x-y,z;y,x,z;x-y,-y,z"},
	{itNumber: 158, hallNumber: 448, hallSymbol: "P 3 -2\"c", shortHM: "P3c1", fullHM: "P 3 c 1",
		ops: "x,y,z;-x+y,-x,z;-x+y,y,z+1/2;-y,-x,z+1/2;-y,x-y,z;x,x-y,z+1/2"},
	{itNumber: 159, hallNumber: 449, hallSymbol: "P 3 -2c", shortHM: "P31c", fullHM: "P 3 1 c",
		ops: "x,y,z;-x,-x+y,z+1/2;-x+y,-x,z;-y,x-y,z;y,x,z+1/2;x-y,-y,z+1/2"},
	{itNumber: 160, hallNumber: 450, hallSymbol: "R 3 -2\"", shortHM: "R3m", fullHM: "R 3 m",
		ops: "x,y,z;-x+y,-x,z;-x+y+1/3,-x+2/3,z+2/3;-x+y+2/3,-x+1/3,z+1/3;-x+y,y,z;-x+y+1/3,y+2/3,z+2/3;" +
			"-x+y+2/3,y+1/3,z+1/3;-y,-x,z;-y+1/3,-x+2/3,z+2/3;-y+2/3,-x+1/3,z+1/3;-y,x-y,z;-y+1/3,x-y+2/3,z+2/3;" +
			"-y+2/3,x-y+1/3,z+1/3;x+1/3,y+2/3,z+2/3;x+2/3,y+1/3,z+1/3;x,x-y,z;x+1/3,x-y+2/3,z+2/3;x+2/3,x-y+1/3,z+1/3"},
	{itNumber: 161, hallNumber: 452, hallSymbol: "R 3 -2\"c", shortHM: "R3c", fullHM: "R 3 c",
		ops: "x,y,z;-x+y,-x,z;-x+y+1/3,-x+2/3,z+2/3;-x+y+2/3,-x+1/3,z+1/3;-x+y,y,z+1/2;-x+y+1/3,y+2/3,z+1/6;" +
			"-x+y+2/3,y+1/3,z+5/6;-y,-x,z+1/2;-y+1/3,-x+2/3,z+1/6;-y+2/3,-x+1/3,z+5/6;-y,x-y,z;-y+1/3,x-y+2/3,z+2/3;" +
			"-y+2/3,x-y+1/3,z+1/3;x+1/3,y+2/3,z+2/3;x+2/3,y+1/3,z+1/3;x,x-y,z+1/2;x+1/3,x-y+2/3,z+1/6;x+2/3,x-y+1/3,z+5/6"},
	{itNumber: 162, hallNumber: 454, hallSymbol: "-P 3 2", shortHM: "P-31m", fullHM: "P -3 1 2/m",
		ops: "x,y,z;-x,-x+y,z;-x,-y,-z;-x+y,-x,z;-x+y,y,-z;-y,-x,-z;" +
			"-y,x-y,z;y,-x+y,-z;y,x,z;x-y,-y,z;x-y,x,-z;x,x-y,-z"},
	{itNumber: 163, hallNumber: 455, hallSymbol: "-P 3 2c", shortHM: "P-31c", fullHM: "P -3 1 2/c",
		ops: "x,y,z;-x,-x+y,z+1/2;-x,-y,-z;-x+y,-x,z;-x+y,y,-z+1/2;-y,-x,-z+1/2;" +
			"-y,x-y,z;y,-x+y,-z;y,x,z+1/2;x-y,-y,z+1/2;x-y,x,-z;x,x-y,-z+1/2"},
	{itNumber: 164, hallNumber: 456, hallSymbol: "-P 3 2\"", shortHM: "P-3m1", fullHM: "P -3 2/m 1",
		ops: "x,y,z;-x,-x+y,-z;-x,-y,-z;-x+y,-x,z;-x+y,y,z;-y,-x,z;" +
			"-y,x-y,z;y,-x+y,-z;y,x,-z;x-y,-y,-z;x-y,x,-z;x,x-y,z"},
	{itNumber: 165, hallNumber: 457, hallSymbol: "-P 3 2\"c", shortHM: "P-3c1", fullHM: "P -3 2/c 1",
		ops: "x,y,z;-x,-x+y,-z+1/2;-x,-y,-z;-x+y,-x,z;-x+y,y,z+1/2;-y,-x,z+1/2;" +
			"-y,x-y,z;y,-x+y,-z;y,x,-z+1/2;x-y,-y,-z+1/2;x-y,x,-z;x,x-y,z+1/2"},
	{itNumber: 166, hallNumber: 458, hallSymbol: "-R 3 2\"", shortHM: "R-3m", fullHM: "R -3 2/m",
		ops: "x,y,z;-x,-x+y,-z;-x+1/3,-x+y+2/3,-z+2/3;-x+2/3,-x+y+1/3,-z+1/3;-x,-y,-z;-x+1/3,-y+2/3,-z+2/3;" +
			"-x+2/3,-y+1/3,-z+1/3;-x+y,-x,z;-x+y+1/3,-x+2/3,z+2/3;-x+y+2/3,-x+1/3,z+1/3;-x+y,y,z;-x+y+1/3,y+2/3,z+2/3;" +
			"-x+y+2/3,y+1/3,z+1/3;-y,-x,z;-y+1/3,-x+2/3,z+2/3;-y+2/3,-x+1/3,z+1/3;-y,x-y,z;-y+1/3,x-y+2/3,z+2/3;" +
			"-y+2/3,x-y+1/3,z+1/3;y,-x+y,-z;y+1/3,-x+y+2/3,-z+2/3;y+2/3,-x+y+1/3,-z+1/3;y,x,-z;y+1/3,x+2/3,-z+2/3;" +
			"y+2/3,x+1/3,-z+1/3;x-y,-y,-z;x-y+1/3,-y+2/3,-z+2/3;x-y+2/3,-y+1/3,-z+1/3;x-y,x,-z;x-y+1/3,x+2/3,-z+2/3;" +
			"x-y+2/3,x+1/3,-z+1/3;x+1/3,y+2/3,z+2/3;x+2/3,y+1/3,z+1/3;x,x-y,z;x+1/3,x-y+2/3,z+2/3;x+2/3,x-y+1/3,z+1/3"},
	{itNumber: 167, hallNumber: 460, hallSymbol: "-R 3 2\"c", shortHM: "R-3c", fullHM: "R -3 2/c",
		ops: "x,y,z;-x,-x+y,-z+1/2;-x+1/3,-x+y+2/3,-z+1/6;-x+2/3,-x+y+1/3,-z+5/6;-x,-y,-z;-x+1/3,-y+2/3,-z+2/3;" +
			"-x+2/3,-y+1/3,-z+1/3;-x+y,-x,z;-x+y+1/3,-x+2/3,z+2/3;-x+y+2/3,-x+1/3,z+1/3;-x+y,y,z+1/2;-x+y+1/3,y+2/3,z+1/6;" +
			"-x+y+2/3,y+1/3,z+5/6;-y,-x,z+1/2;-y+1/3,-x+2/3,z+1/6;-y+2/3,-x+1/3,z+5/6;-y,x-y,z;-y+1/3,x-y+2/3,z+2/3;" +
			"-y+2/3,x-y+1/3,z+1/3;y,-x+y,-z;y+1/3,-x+y+2/3,-z+2/3;y+2/3,-x+y+1/3,-z+1/3;y,x,-z+1/2;y+1/3,x+2/3,-z+1/6;" +
			"y+2/3,x+1/3,-z+5/6;x-y,-y,-z+1/2;x-y+1/3,-y+2/3,-z+1/6;x-y+2/3,-y+1/3,-z+5/6;x-y,x,-z;x-y+1/3,x+2/3,-z+2/3;" +
			"x-y+2/3,x+1/3,-z+1/3;x+1/3,y+2/3,z+2/3;x+2/3,y+1/3,z+1/3;x,x-y,z+1/2;x+1/3,x-y+2/3,z+1/6;x+2/3,x-y+1/3,z+5/6"},
	{itNumber: 168, hallNumber: 462, hallSymbol: "P 6", shortHM: "P6", fullHM: "P 6",
		ops: "x,y,z;-x,-y,z;-x+y,-x,z;-y,x-y,z;y,-x+y,z;x-y,x,z"},
	{itNumber: 169, hallNumber: 463, hallSymbol: "P 61", shortHM: "P6_1", fullHM: "P 6_1",
		ops: "x,y,z;-x,-y,z+1/2;-x+y,-x,z+2/3;-y,x-y,z+1/3;y,-x+y,z+5/6;x-y,x,z+1/6"},
	{itNumber: 170, hallNumber: 464, hallSymbol: "P 65", shortHM: "P6_5", fullHM: "P 6_5",
		ops: "x,y,z;-x,-y,z+1/2;-x+y,-x,z+1/3;-y,x-y,z+2/3;y,-x+y,z+1/6;x-y,x,z+5/6"},
	{itNumber: 171, hallNumber: 465, hallSymbol: "P 62", shortHM: "P6_2", fullHM: "P 6_2",
		ops: "x,y,z;-x,-y,z;-x+y,-x,z+1/3;-y,x-y,z+2/3;y,-x+y,z+2/3;x-y,x,z+1/3"},
	{itNumber: 172, hallNumber: 466, hallSymbol: "P 64", shortHM: "P6_4", fullHM: "P 6_4",
		ops: "x,y,z;-x,-y,z;-x+y,-x,z+2/3;-y,x-y,z+1/3;y,-x+y,z+1/3;x-y,x,z+2/3"},
	{itNumber: 173, hallNumber: 467, hallSymbol: "P 6c", shortHM: "P6_3", fullHM: "P 6_3",
		ops: "x,y,z;-x,-y,z+1/2;-x+y,-x,z;-y,x-y,z;y,-x+y,z+1/2;x-y,x,z+1/2"},
	{itNumber: 174, hallNumber: 468, hallSymbol: "P -6", shortHM: "P-6", fullHM: "P -6",
		ops: "x,y,z;-x+y,-x,-z;-x+y,-x,z;-y,x-y,-z;-y,x-y,z;x,y,-z"},
	{itNumber: 175, hallNumber: 469, hallSymbol: "-P 6", shortHM: "P6/m", fullHM: "P 6/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x+y,-x,-z;-x+y,-x,z;-y,x-y,-z;" +
			"-y,x-y,z;y,-x+y,-z;y,-x+y,z;x-y,x,-z;x-y,x,z;x,y,-z"},
	{itNumber: 176, hallNumber: 470, hallSymbol: "-P 6c", shortHM: "P6_3/m", fullHM: "P 6_3/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z+1/2;-x+y,-x,-z+1/2;-x+y,-x,z;-y,x-y,-z+1/2;" +
			"-y,x-y,z;y,-x+y,-z;y,-x+y,z+1/2;x-y,x,-z;x-y,x,z+1/2;x,y,-z+1/2"},
	{itNumber: 177, hallNumber: 471, hallSymbol: "P 6 2", shortHM: "P622", fullHM: "P 6 2 2",
		ops: "x,y,z;-x,-x+y,-z;-x,-y,z;-x+y,-x,z;-x+y,y,-z;-y,-x,-z;" +
			"-y,x-y,z;y,-x+y,z;y,x,-z;x-y,-y,-z;x-y,x,z;x,x-y,-z"},
	{itNumber: 178, hallNumber: 472, hallSymbol: "P 61 2 (0 0 5)", shortHM: "P6_122", fullHM: "P 6_1 2 2",
		ops: "x,y,z;-x,-x+y,-z+2/3;-x,-y,z+1/2;-x+y,-x,z+2/3;-x+y,y,-z+1/2;-y,-x,-z+5/6;" +
			"-y,x-y,z+1/3;y,-x+y,z+5/6;y,x,-z+1/3;x-y,-y,-z;x-y,x,z+1/6;x,x-y,-z+1/6"},
	{itNumber: 179, hallNumber: 473, hallSymbol: "P 65 2 (0 0 1)", shortHM: "P6_522", fullHM: "P 6_5 2 2",
		ops: "x,y,z;-x,-x+y,-z+1/3;-x,-y,z+1/2;-x+y,-x,z+1/3;-x+y,y,-z+1/2;-y,-x,-z+1/6;" +
			"-y,x-y,z+2/3;y,-x+y,z+1/6;y,x,-z+2/3;x-y,-y,-z;x-y,x,z+5/6;x,x-y,-z+5/6"},
	{itNumber: 180, hallNumber: 474, hallSymbol: "P 62 2 (0 0 4)", shortHM: "P6_222", fullHM: "P 6_2 2 2",
		ops: "x,y,z;-x,-x+y,-z+1/3;-x,-y,z;-x+y,-x,z+1/3;-x+y,y,-z;-y,-x,-z+2/3;" +
			"-y,x-y,z+2/3;y,-x+y,z+2/3;y,x,-z+2/3;x-y,-y,-z;x-y,x,z+1/3;x,x-y,-z+1/3"},
	{itNumber: 181, hallNumber: 475, hallSymbol: "P 64 2 (0 0 2)", shortHM: "P6_422", fullHM: "P 6_4 2 2",
		ops: "x,y,z;-x,-x+y,-z+2/3;-x,-y,z;-x+y,-x,z+2/3;-x+y,y,-z;-y,-x,-z+1/3;" +
			"-y,x-y,z+1/3;y,-x+y,z+1/3;y,x,-z+1/3;x-y,-y,-z;x-y,x,z+2/3;x,x-y,-z+2/3"},
	{itNumber: 182, hallNumber: 476, hallSymbol: "P 6c 2c", shortHM: "P6_322", fullHM: "P 6_3 2 2",
		ops: "x,y,z;-x,-x+y,-z;-x,-y,z+1/2;-x+y,-x,z;-x+y,y,-z+1/2;-y,-x,-z+1/2;" +
			"-y,x-y,z;y,-x+y,z+1/2;y,x,-z;x-y,-y,-z;x-y,x,z+1/2;x,x-y,-z+1/2"},
	{itNumber: 183, hallNumber: 477, hallSymbol: "P 6 -2", shortHM: "P6mm", fullHM: "P 6 m m",
		ops: "x,y,z;-x,-x+y,z;-x,-y,z;-x+y,-x,z;-x+y,y,z;-y,-x,z;" +
			"-y,x-y,z;y,-x+y,z;y,x,z;x-y,-y,z;x-y,x,z;x,x-y,z"},
	{itNumber: 184, hallNumber: 478, hallSymbol: "P 6 -2c", shortHM: "P6cc", fullHM: "P 6 c c",
		ops: "x,y,z;-x,-x+y,z+1/2;-x,-y,z;-x+y,-x,z;-x+y,y,z+1/2;-y,-x,z+1/2;" +
			"-y,x-y,z;y,-x+y,z;y,x,z+1/2;x-y,-y,z+1/2;x-y,x,z;x,x-y,z+1/2"},
	{itNumber: 185, hallNumber: 479, hallSymbol: "P 6c -2", shortHM: "P6_3cm", fullHM: "P 6_3 c m",
		ops: "x,y,z;-x,-x+y,z;-x,-y,z+1/2;-x+y,-x,z;-x+y,y,z+1/2;-y,-x,z+1/2;" +
			"-y,x-y,z;y,-x+y,z+1/2;y,x,z;x-y,-y,z;x-y,x,z+1/2;x,x-y,z+1/2"},
	{itNumber: 186, hallNumber: 480, hallSymbol: "P 6c -2c", shortHM: "P6_3mc", fullHM: "P 6_3 m c",
		ops: "x,y,z;-x,-x+y,z+1/2;-x,-y,z+1/2;-x+y,-x,z;-x+y,y,z;-y,-x,z;" +
			"-y,x-y,z;y,-x+y,z+1/2;y,x,z+1/2;x-y,-y,z+1/2;x-y,x,z+1/2;x,x-y,z"},
	{itNumber: 187, hallNumber: 481, hallSymbol: "P -6 2", shortHM: "P-6m2", fullHM: "P -6 m 2",
		ops: "x,y,z;-x+y,-x,-z;-x+y,-x,z;-x+y,y,-z;-x+y,y,z;-y,-x,-z;" +
			"-y,-x,z;-y,x-y,-z;-y,x-y,z;x,y,-z;x,x-y,-z;x,x-y,z"},
	{itNumber: 188, hallNumber: 482, hallSymbol: "P -6c 2", shortHM: "P-6c2", fullHM: "P -6 c 2",
		ops: "x,y,z;-x+y,-x,-z+1/2;-x+y,-x,z;-x+y,y,-z;-x+y,y,z+1/2;-y,-x,-z;" +
			"-y,-x,z+1/2;-y,x-y,-z+1/2;-y,x-y,z;x,y,-z+1/2;x,x-y,-z;x,x-y,z+1/2"},
	{itNumber: 189, hallNumber: 483, hallSymbol: "P -6 -2", shortHM: "P-62m", fullHM: "P -6 2 m",
		ops: "x,y,z;-x,-x+y,-z;-x,-x+y,z;-x+y,-x,-z;-x+y,-x,z;-y,x-y,-z;" +
			"-y,x-y,z;y,x,-z;y,x,z;x-y,-y,-z;x-y,-y,z;x,y,-z"},
	{itNumber: 190, hallNumber: 484, hallSymbol: "P -6c -2c", shortHM: "P-62c", fullHM: "P -6 2 c",
		ops: "x,y,z;-x,-x+y,-z;-x,-x+y,z+1/2;-x+y,-x,-z+1/2;-x+y,-x,z;-y,x-y,-z+1/2;" +
			"-y,x-y,z;y,x,-z;y,x,z+1/2;x-y,-y,-z;x-y,-y,z+1/2;x,y,-z+1/2"},
	{itNumber: 191, hallNumber: 485, hallSymbol: "-P 6 2", shortHM: "P6/mmm", fullHM: "P 6/m 2/m 2/m",
		ops: "x,y,z;-x,-x+y,-z;-x,-x+y,z;-x,-y,-z;-x,-y,z;-x+y,-x,-z;" +
			"-x+y,-x,z;-x+y,y,-z;-x+y,y,z;-y,-x,-z;-y,-x,z;-y,x-y,-z;" +
			"-y,x-y,z;y,-x+y,-z;y,-x+y,z;y,x,-z;y,x,z;x-y,-y,-z;" +
			"x-y,-y,z;x-y,x,-z;x-y,x,z;x,y,-z;x,x-y,-z;x,x-y,z"},
	{itNumber: 192, hallNumber: 486, hallSymbol: "-P 6 2c", shortHM: "P6/mcc", fullHM: "P 6/m 2/c 2/c",
		ops: "x,y,z;-x,-x+y,-z+1/2;-x,-x+y,z+1/2;-x,-y,-z;-x,-y,z;-x+y,-x,-z;" +
			"-x+y,-x,z;-x+y,y,-z+1/2;-x+y,y,z+1/2;-y,-x,-z+1/2;-y,-x,z+1/2;-y,x-y,-z;" +
			"-y,x-y,z;y,-x+y,-z;y,-x+y,z;y,x,-z+1/2;y,x,z+1/2;x-y,-y,-z+1/2;" +
			"x-y,-y,z+1/2;x-y,x,-z;x-y,x,z;x,y,-z;x,x-y,-z+1/2;x,x-y,z+1/2"},
	{itNumber: 193, hallNumber: 487, hallSymbol: "-P 6c 2", shortHM: "P6_3/mcm", fullHM: "P 6_3/m 2/c 2/m",
		ops: "x,y,z;-x,-x+y,-z+1/2;-x,-x+y,z;-x,-y,-z;-x,-y,z+1/2;-x+y,-x,-z+1/2;" +
			"-x+y,-x,z;-x+y,y,-z;-x+y,y,z+1/2;-y,-x,-z;-y,-x,z+1/2;-y,x-y,-z+1/2;" +
			"-y,x-y,z;y,-x+y,-z;y,-x+y,z+1/2;y,x,-z+1/2;y,x,z;x-y,-y,-z+1/2;" +
			"x-y,-y,z;x-y,x,-z;x-y,x,z+1/2;x,y,-z+1/2;x,x-y,-z;x,x-y,z+1/2"},
	{itNumber: 194, hallNumber: 488, hallSymbol: "-P 6c 2c", shortHM: "P6_3/mmc", fullHM: "P 6_3/m 2/m 2/c",
		ops: "x,y,z;-x,-x+y,-z;-x,-x+y,z+1/2;-x,-y,-z;-x,-y,z+1/2;-x+y,-x,-z+1/2;" +
			"-x+y,-x,z;-x+y,y,-z+1/2;-x+y,y,z;-y,-x,-z+1/2;-y,-x,z;-y,x-y,-z+1/2;" +
			"-y,x-y,z;y,-x+y,-z;y,-x+y,z+1/2;y,x,-z;y,x,z+1/2;x-y,-y,-z;" +
			"x-y,-y,z+1/2;x-y,x,-z;x-y,x,z+1/2;x,y,-z+1/2;x,x-y,-z+1/2;x,x-y,z"},
	{itNumber: 195, hallNumber: 489, hallSymbol: "P 2 2 3", shortHM: "P23", fullHM: "P 2 3",
		ops: "x,y,z;-x,-y,z;-x,y,-z;-y,-z,x;-y,z,-x;-z,-x,y;" +
			"-z,x,-y;z,-x,-y;z,x,y;y,-z,-x;y,z,x;x,-y,-z"},
	{itNumber: 196, hallNumber: 490, hallSymbol: "F 2 2 3", shortHM: "F23", fullHM: "F 2 3",
		ops: "x,y,z;-x,-y,z;-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x,y,-z;" +
			"-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;-x+1/2,y+1/2,-z;-y,-z,x;-y,-z+1/2,x+1/2;-y+1/2,-z,x+1/2;" +
			"-y+1/2,-z+1/2,x;-y,z,-x;-y,z+1/2,-x+1/2;-y+1/2,z,-x+1/2;-y+1/2,z+1/2,-x;-z,-x,y;" +
			"-z,-x+1/2,y+1/2;-z+1/2,-x,y+1/2;-z+1/2,-x+1/2,y;-z,x,-y;-z,x+1/2,-y+1/2;-z+1/2,x,-y+1/2;" +
			"-z+1/2,x+1/2,-y;z,-x,-y;z,-x+1/2,-y+1/2;z+1/2,-x,-y+1/2;z+1/2,-x+1/2,-y;z,x,y;" +
			"z,x+1/2,y+1/2;z+1/2,x,y+1/2;z+1/2,x+1/2,y;y,-z,-x;y,-z+1/2,-x+1/2;y+1/2,-z,-x+1/2;" +
			"y+1/2,-z+1/2,-x;y,z,x;y,z+1/2,x+1/2;y+1/2,z,x+1/2;y+1/2,z+1/2,x;x,-y,-z;" +
			"x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;x+1/2,-y+1/2,-z;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 197, hallNumber: 491, hallSymbol: "I 2 2 3", shortHM: "I23", fullHM: "I 2 3",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,-z;-x+1/2,y+1/2,-z+1/2;-y,-z,x;" +
			"-y+1/2,-z+1/2,x+1/2;-y,z,-x;-y+1/2,z+1/2,-x+1/2;-z,-x,y;-z+1/2,-x+1/2,y+1/2;-z,x,-y;" +
			"-z+1/2,x+1/2,-y+1/2;z,-x,-y;z+1/2,-x+1/2,-y+1/2;z,x,y;z+1/2,x+1/2,y+1/2;y,-z,-x;" +
			"y+1/2,-z+1/2,-x+1/2;y,z,x;y+1/2,z+1/2,x+1/2;x,-y,-z;x+1/2,-y+1/2,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 198, hallNumber: 492, hallSymbol: "P 2ac 2ab 3", shortHM: "P2_13", fullHM: "P 2_1 3",
		ops: "x,y,z;-x+1/2,-y,z+1/2;-x,y+1/2,-z+1/2;-y+1/2,-z,x+1/2;-y,z+1/2,-x+1/2;-z+1/2,-x,y+1/2;" +
			"-z,x+1/2,-y+1/2;z+1/2,-x+1/2,-y;z,x,y;y+1/2,-z+1/2,-x;y,z,x;x+1/2,-y+1/2,-z"},
	{itNumber: 199, hallNumber: 493, hallSymbol: "I 2b 2c 3", shortHM: "I2_13", fullHM: "I 2_1 3",
		ops: "x,y,z;-x,-y+1/2,z;-x+1/2,-y,z+1/2;-x,y+1/2,-z+1/2;-x+1/2,y,-z;-y,-z+1/2,x;" +
			"-y+1/2,-z,x+1/2;-y,z+1/2,-x+1/2;-y+1/2,z,-x;-z,-x+1/2,y;-z+1/2,-x,y+1/2;-z,x+1/2,-y+1/2;" +
			"-z+1/2,x,-y;z,-x,-y+1/2;z+1/2,-x+1/2,-y;z,x,y;z+1/2,x+1/2,y+1/2;y,-z,-x+1/2;" +
			"y+1/2,-z+1/2,-x;y,z,x;y+1/2,z+1/2,x+1/2;x,-y,-z+1/2;x+1/2,-y+1/2,-z;x+1/2,y+1/2,z+1/2"},
	{itNumber: 200, hallNumber: 494, hallSymbol: "-P 2 2 3", shortHM: "Pm-3", fullHM: "P 2/m -3",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x,y,-z;-x,y,z;-y,-z,-x;" +
			"-y,-z,x;-y,z,-x;-y,z,x;-z,-x,-y;-z,-x,y;-z,x,-y;" +
			"-z,x,y;z,-x,-y;z,-x,y;z,x,-y;z,x,y;y,-z,-x;" +
			"y,-z,x;y,z,-x;y,z,x;x,-y,-z;x,-y,z;x,y,-z"},
	{itNumber: 201, hallNumber: 495, hallSymbol: "P 2 2 3 -1n", shortHM: "Pn-3", fullHM: "P 2/n -3",
		ops: "x,y,z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x,y,-z;-x+1/2,y+1/2,z+1/2;-y+1/2,-z+1/2,-x+1/2;" +
			"-y,-z,x;-y,z,-x;-y+1/2,z+1/2,x+1/2;-z+1/2,-x+1/2,-y+1/2;-z,-x,y;-z,x,-y;" +
			"-z+1/2,x+1/2,y+1/2;z,-x,-y;z+1/2,-x+1/2,y+1/2;z+1/2,x+1/2,-y+1/2;z,x,y;y,-z,-x;" +
			"y+1/2,-z+1/2,x+1/2;y+1/2,z+1/2,-x+1/2;y,z,x;x,-y,-z;x+1/2,-y+1/2,z+1/2;x+1/2,y+1/2,-z+1/2"},
	{itNumber: 202, hallNumber: 497, hallSymbol: "-F 2 2 3", shortHM: "Fm-3", fullHM: "F 2/m -3",
		ops: "x,y,z;-x,-y,-z;-x,-y+1/2,-z+1/2;-x+1/2,-y,-z+1/2;-x+1/2,-y+1/2,-z;-x,-y,z;" +
			"-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x,y,-z;-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;" +
			"-x+1/2,y+1/2,-z;-x,y,z;-x,y+1/2,z+1/2;-x+1/2,y,z+1/2;-x+1/2,y+1/2,z;-y,-z,-x;" +
			"-y,-z+1/2,-x+1/2;-y+1/2,-z,-x+1/2;-y+1/2,-z+1/2,-x;-y,-z,x;-y,-z+1/2,x+1/2;-y+1/2,-z,x+1/2;" +
			"-y+1/2,-z+1/2,x;-y,z,-x;-y,z+1/2,-x+1/2;-y+1/2,z,-x+1/2;-y+1/2,z+1/2,-x;-y,z,x;" +
			"-y,z+1/2,x+1/2;-y+1/2,z,x+1/2;-y+1/2,z+1/2,x;-z,-x,-y;-z,-x+1/2,-y+1/2;-z+1/2,-x,-y+1/2;" +
			"-z+1/2,-x+1/2,-y;-z,-x,y;-z,-x+1/2,y+1/2;-z+1/2,-x,y+1/2;-z+1/2,-x+1/2,y;-z,x,-y;" +
			"-z,x+1/2,-y+1/2;-z+1/2,x,-y+1/2;-z+1/2,x+1/2,-y;-z,x,y;-z,x+1/2,y+1/2;-z+1/2,x,y+1/2;" +
			"-z+1/2,x+1/2,y;z,-x,-y;z,-x+1/2,-y+1/2;z+1/2,-x,-y+1/2;z+1/2,-x+1/2,-y;z,-x,y;" +
			"z,-x+1/2,y+1/2;z+1/2,-x,y+1/2;z+1/2,-x+1/2,y;z,x,-y;z,x+1/2,-y+1/2;z+1/2,x,-y+1/2;" +
			"z+1/2,x+1/2,-y;z,x,y;z,x+1/2,y+1/2;z+1/2,x,y+1/2;z+1/2,x+1/2,y;y,-z,-x;" +
			"y,-z+1/2,-x+1/2;y+1/2,-z,-x+1/2;y+1/2,-z+1/2,-x;y,-z,x;y,-z+1/2,x+1/2;y+1/2,-z,x+1/2;" +
			"y+1/2,-z+1/2,x;y,z,-x;y,z+1/2,-x+1/2;y+1/2,z,-x+1/2;y+1/2,z+1/2,-x;y,z,x;" +
			"y,z+1/2,x+1/2;y+1/2,z,x+1/2;y+1/2,z+1/2,x;x,-y,-z;x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;" +
			"x+1/2,-y+1/2,-z;x,-y,z;x,-y+1/2,z+1/2;x+1/2,-y,z+1/2;x+1/2,-y+1/2,z;x,y,-z;" +
			"x,y+1/2,-z+1/2;x+1/2,y,-z+1/2;x+1/2,y+1/2,-z;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 203, hallNumber: 498, hallSymbol: "F 2 2 3 -1d", shortHM: "Fd-3", fullHM: "F 2/d -3",
		ops: "x,y,z;-x+1/4,-y+1/4,-z+1/4;-x+1/4,-y+3/4,-z+3/4;-x+3/4,-y+1/4,-z+3/4;-x+3/4,-y+3/4,-z+1/4;-x,-y,z;" +
			"-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x,y,-z;-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;" +
			"-x+1/2,y+1/2,-z;-x+1/4,y+1/4,z+1/4;-x+1/4,y+3/4,z+3/4;-x+3/4,y+1/4,z+3/4;-x+3/4,y+3/4,z+1/4;-y+1/4,-z+1/4,-x+1/4;" +
			"-y+1/4,-z+3/4,-x+3/4;-y+3/4,-z+1/4,-x+3/4;-y+3/4,-z+3/4,-x+1/4;-y,-z,x;-y,-z+1/2,x+1/2;-y+1/2,-z,x+1/2;" +
			"-y+1/2,-z+1/2,x;-y,z,-x;-y,z+1/2,-x+1/2;-y+1/2,z,-x+1/2;-y+1/2,z+1/2,-x;-y+1/4,z+1/4,x+1/4;" +
			"-y+1/4,z+3/4,x+3/4;-y+3/4,z+1/4,x+3/4;-y+3/4,z+3/4,x+1/4;-z+1/4,-x+1/4,-y+1/4;-z+1/4,-x+3/4,-y+3/4;-z+3/4,-x+1/4,-y+3/4;" +
			"-z+3/4,-x+3/4,-y+1/4;-z,-x,y;-z,-x+1/2,y+1/2;-z+1/2,-x,y+1/2;-z+1/2,-x+1/2,y;-z,x,-y;" +
			"-z,x+1/2,-y+1/2;-z+1/2,x,-y+1/2;-z+1/2,x+1/2,-y;-z+1/4,x+1/4,y+1/4;-z+1/4,x+3/4,y+3/4;-z+3/4,x+1/4,y+3/4;" +
			"-z+3/4,x+3/4,y+1/4;z,-x,-y;z,-x+1/2,-y+1/2;z+1/2,-x,-y+1/2;z+1/2,-x+1/2,-y;z+1/4,-x+1/4,y+1/4;" +
			"z+1/4,-x+3/4,y+3/4;z+3/4,-x+1/4,y+3/4;z+3/4,-x+3/4,y+1/4;z+1/4,x+1/4,-y+1/4;z+1/4,x+3/4,-y+3/4;z+3/4,x+1/4,-y+3/4;" +
			"z+3/4,x+3/4,-y+1/4;z,x,y;z,x+1/2,y+1/2;z+1/2,x,y+1/2;z+1/2,x+1/2,y;y,-z,-x;" +
			"y,-z+1/2,-x+1/2;y+1/2,-z,-x+1/2;y+1/2,-z+1/2,-x;y+1/4,-z+1/4,x+1/4;y+1/4,-z+3/4,x+3/4;y+3/4,-z+1/4,x+3/4;" +
			"y+3/4,-z+3/4,x+1/4;y+1/4,z+1/4,-x+1/4;y+1/4,z+3/4,-x+3/4;y+3/4,z+1/4,-x+3/4;y+3/4,z+3/4,-x+1/4;y,z,x;" +
			"y,z+1/2,x+1/2;y+1/2,z,x+1/2;y+1/2,z+1/2,x;x,-y,-z;x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;" +
			"x+1/2,-y+1/2,-z;x+1/4,-y+1/4,z+1/4;x+1/4,-y+3/4,z+3/4;x+3/4,-y+1/4,z+3/4;x+3/4,-y+3/4,z+1/4;x+1/4,y+1/4,-z+1/4;" +
			"x+1/4,y+3/4,-z+3/4;x+3/4,y+1/4,-z+3/4;x+3/4,y+3/4,-z+1/4;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 204, hallNumber: 500, hallSymbol: "-I 2 2 3", shortHM: "Im-3", fullHM: "I 2/m -3",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,y,-z;" +
			"-x+1/2,y+1/2,-z+1/2;-x,y,z;-x+1/2,y+1/2,z+1/2;-y,-z,-x;-y+1/2,-z+1/2,-x+1/2;-y,-z,x;" +
			"-y+1/2,-z+1/2,x+1/2;-y,z,-x;-y+1/2,z+1/2,-x+1/2;-y,z,x;-y+1/2,z+1/2,x+1/2;-z,-x,-y;" +
			"-z+1/2,-x+1/2,-y+1/2;-z,-x,y;-z+1/2,-x+1/2,y+1/2;-z,x,-y;-z+1/2,x+1/2,-y+1/2;-z,x,y;" +
			"-z+1/2,x+1/2,y+1/2;z,-x,-y;z+1/2,-x+1/2,-y+1/2;z,-x,y;z+1/2,-x+1/2,y+1/2;z,x,-y;" +
			"z+1/2,x+1/2,-y+1/2;z,x,y;z+1/2,x+1/2,y+1/2;y,-z,-x;y+1/2,-z+1/2,-x+1/2;y,-z,x;" +
			"y+1/2,-z+1/2,x+1/2;y,z,-x;y+1/2,z+1/2,-x+1/2;y,z,x;y+1/2,z+1/2,x+1/2;x,-y,-z;" +
			"x+1/2,-y+1/2,-z+1/2;x,-y,z;x+1/2,-y+1/2,z+1/2;x,y,-z;x+1/2,y+1/2,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 205, hallNumber: 501, hallSymbol: "-P 2ac 2ab 3", shortHM: "Pa-3", fullHM: "P 2_1/a -3",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y,z+1/2;-x,y+1/2,-z+1/2;-x+1/2,y+1/2,z;-y,-z,-x;" +
			"-y+1/2,-z,x+1/2;-y,z+1/2,-x+1/2;-y+1/2,z+1/2,x;-z,-x,-y;-z+1/2,-x,y+1/2;-z,x+1/2,-y+1/2;" +
			"-z+1/2,x+1/2,y;z+1/2,-x+1/2,-y;z,-x+1/2,y+1/2;z+1/2,x,-y+1/2;z,x,y;y+1/2,-z+1/2,-x;" +
			"y,-z+1/2,x+1/2;y+1/2,z,-x+1/2;y,z,x;x+1/2,-y+1/2,-z;x,-y+1/2,z+1/2;x+1/2,y,-z+1/2"},
	{itNumber: 206, hallNumber: 502, hallSymbol: "-I 2b 2c 3", shortHM: "Ia-3", fullHM: "I 2_1/a -3",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z+1/2;-x,-y+1/2,z;-x+1/2,-y,z+1/2;-x,y+1/2,-z+1/2;" +
			"-x+1/2,y,-z;-x,y,z+1/2;-x+1/2,y+1/2,z;-y,-z,-x;-y+1/2,-z+1/2,-x+1/2;-y,-z+1/2,x;" +
			"-y+1/2,-z,x+1/2;-y,z+1/2,-x+1/2;-y+1/2,z,-x;-y,z,x+1/2;-y+1/2,z+1/2,x;-z,-x,-y;" +
			"-z+1/2,-x+1/2,-y+1/2;-z,-x+1/2,y;-z+1/2,-x,y+1/2;-z,x+1/2,-y+1/2;-z+1/2,x,-y;-z,x,y+1/2;" +
			"-z+1/2,x+1/2,y;z,-x,-y+1/2;z+1/2,-x+1/2,-y;z,-x+1/2,y+1/2;z+1/2,-x,y;z,x+1/2,-y;" +
			"z+1/2,x,-y+1/2;z,x,y;z+1/2,x+1/2,y+1/2;y,-z,-x+1/2;y+1/2,-z+1/2,-x;y,-z+1/2,x+1/2;" +
			"y+1/2,-z,x;y,z+1/2,-x;y+1/2,z,-x+1/2;y,z,x;y+1/2,z+1/2,x+1/2;x,-y,-z+1/2;" +
			"x+1/2,-y+1/2,-z;x,-y+1/2,z+1/2;x+1/2,-y,z;x,y+1/2,-z;x+1/2,y,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 207, hallNumber: 503, hallSymbol: "P 4 2 3", shortHM: "P432", fullHM: "P 4 3 2",
		ops: "x,y,z;-x,-y,z;-x,-z,-y;-x,z,y;-x,y,-z;-y,-x,-z;" +
			"-y,-z,x;-y,z,-x;-y,x,z;-z,-x,y;-z,-y,-x;-z,y,x;" +
			"-z,x,-y;z,-x,-y;z,-y,x;z,y,-x;z,x,y;y,-x,z;" +
			"y,-z,-x;y,z,x;y,x,-z;x,-y,-z;x,-z,y;x,z,-y"},
	{itNumber: 208, hallNumber: 504, hallSymbol: "P 4n 2 3", shortHM: "P4_232", fullHM: "P 4_2 3 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-z+1/2,-y+1/2;-x+1/2,z+1/2,y+1/2;-x,y,-z;-y+1/2,-x+1/2,-z+1/2;" +
			"-y,-z,x;-y,z,-x;-y+1/2,x+1/2,z+1/2;-z,-x,y;-z+1/2,-y+1/2,-x+1/2;-z+1/2,y+1/2,x+1/2;" +
			"-z,x,-y;z,-x,-y;z+1/2,-y+1/2,x+1/2;z+1/2,y+1/2,-x+1/2;z,x,y;y+1/2,-x+1/2,z+1/2;" +
			"y,-z,-x;y,z,x;y+1/2,x+1/2,-z+1/2;x,-y,-z;x+1/2,-z+1/2,y+1/2;x+1/2,z+1/2,-y+1/2"},
	{itNumber: 209, hallNumber: 505, hallSymbol: "F 4 2 3", shortHM: "F432", fullHM: "F 4 3 2",
		ops: "x,y,z;-x,-y,z;-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x,-z,-y;" +
			"-x,-z+1/2,-y+1/2;-x+1/2,-z,-y+1/2;-x+1/2,-z+1/2,-y;-x,z,y;-x,z+1/2,y+1/2;-x+1/2,z,y+1/2;" +
			"-x+1/2,z+1/2,y;-x,y,-z;-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;-x+1/2,y+1/2,-z;-y,-x,-z;" +
			"-y,-x+1/2,-z+1/2;-y+1/2,-x,-z+1/2;-y+1/2,-x+1/2,-z;-y,-z,x;-y,-z+1/2,x+1/2;-y+1/2,-z,x+1/2;" +
			"-y+1/2,-z+1/2,x;-y,z,-x;-y,z+1/2,-x+1/2;-y+1/2,z,-x+1/2;-y+1/2,z+1/2,-x;-y,x,z;" +
			"-y,x+1/2,z+1/2;-y+1/2,x,z+1/2;-y+1/2,x+1/2,z;-z,-x,y;-z,-x+1/2,y+1/2;-z+1/2,-x,y+1/2;" +
			"-z+1/2,-x+1/2,y;-z,-y,-x;-z,-y+1/2,-x+1/2;-z+1/2,-y,-x+1/2;-z+1/2,-y+1/2,-x;-z,y,x;" +
			"-z,y+1/2,x+1/2;-z+1/2,y,x+1/2;-z+1/2,y+1/2,x;-z,x,-y;-z,x+1/2,-y+1/2;-z+1/2,x,-y+1/2;" +
			"-z+1/2,x+1/2,-y;z,-x,-y;z,-x+1/2,-y+1/2;z+1/2,-x,-y+1/2;z+1/2,-x+1/2,-y;z,-y,x;" +
			"z,-y+1/2,x+1/2;z+1/2,-y,x+1/2;z+1/2,-y+1/2,x;z,y,-x;z,y+1/2,-x+1/2;z+1/2,y,-x+1/2;" +
			"z+1/2,y+1/2,-x;z,x,y;z,x+1/2,y+1/2;z+1/2,x,y+1/2;z+1/2,x+1/2,y;y,-x,z;" +
			"y,-x+1/2,z+1/2;y+1/2,-x,z+1/2;y+1/2,-x+1/2,z;y,-z,-x;y,-z+1/2,-x+1/2;y+1/2,-z,-x+1/2;" +
			"y+1/2,-z+1/2,-x;y,z,x;y,z+1/2,x+1/2;y+1/2,z,x+1/2;y+1/2,z+1/2,x;y,x,-z;" +
			"y,x+1/2,-z+1/2;y+1/2,x,-z+1/2;y+1/2,x+1/2,-z;x,-y,-z;x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;" +
			"x+1/2,-y+1/2,-z;x,-z,y;x,-z+1/2,y+1/2;x+1/2,-z,y+1/2;x+1/2,-z+1/2,y;x,z,-y;" +
			"x,z+1/2,-y+1/2;x+1/2,z,-y+1/2;x+1/2,z+1/2,-y;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 210, hallNumber: 506, hallSymbol: "F 4d 2 3", shortHM: "F4_132", fullHM: "F 4_1 3 2",
		ops: "x,y,z;-x,-y,z;-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x+1/4,-z+1/4,-y+1/4;" +
			"-x+1/4,-z+3/4,-y+3/4;-x+3/4,-z+1/4,-y+3/4;-x+3/4,-z+3/4,-y+1/4;-x+1/4,z+1/4,y+1/4;-x+1/4,z+3/4,y+3/4;-x+3/4,z+1/4,y+3/4;" +
			"-x+3/4,z+3/4,y+1/4;-x,y,-z;-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;-x+1/2,y+1/2,-z;-y+1/4,-x+1/4,-z+1/4;" +
			"-y+1/4,-x+3/4,-z+3/4;-y+3/4,-x+1/4,-z+3/4;-y+3/4,-x+3/4,-z+1/4;-y,-z,x;-y,-z+1/2,x+1/2;-y+1/2,-z,x+1/2;" +
			"-y+1/2,-z+1/2,x;-y,z,-x;-y,z+1/2,-x+1/2;-y+1/2,z,-x+1/2;-y+1/2,z+1/2,-x;-y+1/4,x+1/4,z+1/4;" +
			"-y+1/4,x+3/4,z+3/4;-y+3/4,x+1/4,z+3/4;-y+3/4,x+3/4,z+1/4;-z,-x,y;-z,-x+1/2,y+1/2;-z+1/2,-x,y+1/2;" +
			"-z+1/2,-x+1/2,y;-z+1/4,-y+1/4,-x+1/4;-z+1/4,-y+3/4,-x+3/4;-z+3/4,-y+1/4,-x+3/4;-z+3/4,-y+3/4,-x+1/4;-z+1/4,y+1/4,x+1/4;" +
			"-z+1/4,y+3/4,x+3/4;-z+3/4,y+1/4,x+3/4;-z+3/4,y+3/4,x+1/4;-z,x,-y;-z,x+1/2,-y+1/2;-z+1/2,x,-y+1/2;" +
			"-z+1/2,x+1/2,-y;z,-x,-y;z,-x+1/2,-y+1/2;z+1/2,-x,-y+1/2;z+1/2,-x+1/2,-y;z+1/4,-y+1/4,x+1/4;" +
			"z+1/4,-y+3/4,x+3/4;z+3/4,-y+1/4,x+3/4;z+3/4,-y+3/4,x+1/4;z+1/4,y+1/4,-x+1/4;z+1/4,y+3/4,-x+3/4;z+3/4,y+1/4,-x+3/4;" +
			"z+3/4,y+3/4,-x+1/4;z,x,y;z,x+1/2,y+1/2;z+1/2,x,y+1/2;z+1/2,x+1/2,y;y+1/4,-x+1/4,z+1/4;" +
			"y+1/4,-x+3/4,z+3/4;y+3/4,-x+1/4,z+3/4;y+3/4,-x+3/4,z+1/4;y,-z,-x;y,-z+1/2,-x+1/2;y+1/2,-z,-x+1/2;" +
			"y+1/2,-z+1/2,-x;y,z,x;y,z+1/2,x+1/2;y+1/2,z,x+1/2;y+1/2,z+1/2,x;y+1/4,x+1/4,-z+1/4;" +
			"y+1/4,x+3/4,-z+3/4;y+3/4,x+1/4,-z+3/4;y+3/4,x+3/4,-z+1/4;x,-y,-z;x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;" +
			"x+1/2,-y+1/2,-z;x+1/4,-z+1/4,y+1/4;x+1/4,-z+3/4,y+3/4;x+3/4,-z+1/4,y+3/4;x+3/4,-z+3/4,y+1/4;x+1/4,z+1/4,-y+1/4;" +
			"x+1/4,z+3/4,-y+3/4;x+3/4,z+1/4,-y+3/4;x+3/4,z+3/4,-y+1/4;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 211, hallNumber: 507, hallSymbol: "I 4 2 3", shortHM: "I432", fullHM: "I 4 3 2",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,-z,-y;-x+1/2,-z+1/2,-y+1/2;-x,z,y;" +
			"-x+1/2,z+1/2,y+1/2;-x,y,-z;-x+1/2,y+1/2,-z+1/2;-y,-x,-z;-y+1/2,-x+1/2,-z+1/2;-y,-z,x;" +
			"-y+1/2,-z+1/2,x+1/2;-y,z,-x;-y+1/2,z+1/2,-x+1/2;-y,x,z;-y+1/2,x+1/2,z+1/2;-z,-x,y;" +
			"-z+1/2,-x+1/2,y+1/2;-z,-y,-x;-z+1/2,-y+1/2,-x+1/2;-z,y,x;-z+1/2,y+1/2,x+1/2;-z,x,-y;" +
			"-z+1/2,x+1/2,-y+1/2;z,-x,-y;z+1/2,-x+1/2,-y+1/2;z,-y,x;z+1/2,-y+1/2,x+1/2;z,y,-x;" +
			"z+1/2,y+1/2,-x+1/2;z,x,y;z+1/2,x+1/2,y+1/2;y,-x,z;y+1/2,-x+1/2,z+1/2;y,-z,-x;" +
			"y+1/2,-z+1/2,-x+1/2;y,z,x;y+1/2,z+1/2,x+1/2;y,x,-z;y+1/2,x+1/2,-z+1/2;x,-y,-z;" +
			"x+1/2,-y+1/2,-z+1/2;x,-z,y;x+1/2,-z+1/2,y+1/2;x,z,-y;x+1/2,z+1/2,-y+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 212, hallNumber: 508, hallSymbol: "P 4acd 2ab 3", shortHM: "P4_332", fullHM: "P 4_3 3 2",
		ops: "x,y,z;-x+1/2,-y,z+1/2;-x+1/4,-z+1/4,-y+1/4;-x+3/4,z+1/4,y+3/4;-x,y+1/2,-z+1/2;-y+1/4,-x+1/4,-z+1/4;" +
			"-y+1/2,-z,x+1/2;-y,z+1/2,-x+1/2;-y+3/4,x+1/4,z+3/4;-z+1/2,-x,y+1/2;-z+1/4,-y+1/4,-x+1/4;-z+3/4,y+1/4,x+3/4;" +
			"-z,x+1/2,-y+1/2;z+1/2,-x+1/2,-y;z+3/4,-y+3/4,x+1/4;z+1/4,y+3/4,-x+3/4;z,x,y;y+3/4,-x+3/4,z+1/4;" +
			"y+1/2,-z+1/2,-x;y,z,x;y+1/4,x+3/4,-z+3/4;x+1/2,-y+1/2,-z;x+3/4,-z+3/4,y+1/4;x+1/4,z+3/4,-y+3/4"},
	{itNumber: 213, hallNumber: 509, hallSymbol: "P 4bd 2ab 3", shortHM: "P4_132", fullHM: "P 4_1 3 2",
		ops: "x,y,z;-x+1/2,-y,z+1/2;-x+3/4,-z+3/4,-y+3/4;-x+1/4,z+3/4,y+1/4;-x,y+1/2,-z+1/2;-y+3/4,-x+3/4,-z+3/4;" +
			"-y+1/2,-z,x+1/2;-y,z+1/2,-x+1/2;-y+1/4,x+3/4,z+1/4;-z+1/2,-x,y+1/2;-z+3/4,-y+3/4,-x+3/4;-z+1/4,y+3/4,x+1/4;" +
			"-z,x+1/2,-y+1/2;z+1/2,-x+1/2,-y;z+1/4,-y+1/4,x+3/4;z+3/4,y+1/4,-x+1/4;z,x,y;y+1/4,-x+1/4,z+3/4;" +
			"y+1/2,-z+1/2,-x;y,z,x;y+3/4,x+1/4,-z+1/4;x+1/2,-y+1/2,-z;x+1/4,-z+1/4,y+3/4;x+3/4,z+1/4,-y+1/4"},
	{itNumber: 214, hallNumber: 510, hallSymbol: "I 4bd 2c 3", shortHM: "I4_132", fullHM: "I 4_1 3 2",
		ops: "x,y,z;-x,-y+1/2,z;-x+1/2,-y,z+1/2;-x+1/4,-z+1/4,-y+1/4;-x+3/4,-z+3/4,-y+3/4;-x+1/4,z+3/4,y+1/4;" +
			"-x+3/4,z+1/4,y+3/4;-x,y+1/2,-z+1/2;-x+1/2,y,-z;-y+1/4,-x+1/4,-z+1/4;-y+3/4,-x+3/4,-z+3/4;-y,-z+1/2,x;" +
			"-y+1/2,-z,x+1/2;-y,z+1/2,-x+1/2;-y+1/2,z,-x;-y+1/4,x+3/4,z+1/4;-y+3/4,x+1/4,z+3/4;-z,-x+1/2,y;" +
			"-z+1/2,-x,y+1/2;-z+1/4,-y+1/4,-x+1/4;-z+3/4,-y+3/4,-x+3/4;-z+1/4,y+3/4,x+1/4;-z+3/4,y+1/4,x+3/4;-z,x+1/2,-y+1/2;" +
			"-z+1/2,x,-y;z,-x,-y+1/2;z+1/2,-x+1/2,-y;z+1/4,-y+1/4,x+3/4;z+3/4,-y+3/4,x+1/4;z+1/4,y+3/4,-x+3/4;" +
			"z+3/4,y+1/4,-x+1/4;z,x,y;z+1/2,x+1/2,y+1/2;y+1/4,-x+1/4,z+3/4;y+3/4,-x+3/4,z+1/4;y,-z,-x+1/2;" +
			"y+1/2,-z+1/2,-x;y,z,x;y+1/2,z+1/2,x+1/2;y+1/4,x+3/4,-z+3/4;y+3/4,x+1/4,-z+1/4;x,-y,-z+1/2;" +
			"x+1/2,-y+1/2,-z;x+1/4,-z+1/4,y+3/4;x+3/4,-z+3/4,y+1/4;x+1/4,z+3/4,-y+3/4;x+3/4,z+1/4,-y+1/4;x+1/2,y+1/2,z+1/2"},
	{itNumber: 215, hallNumber: 511, hallSymbol: "P -4 2 3", shortHM: "P-43m", fullHM: "P -4 3 m",
		ops: "x,y,z;-x,-y,z;-x,-z,y;-x,z,-y;-x,y,-z;-y,-x,z;" +
			"-y,-z,x;-y,z,-x;-y,x,-z;-z,-x,y;-z,-y,x;-z,y,-x;" +
			"-z,x,-y;z,-x,-y;z,-y,-x;z,y,x;z,x,y;y,-x,-z;" +
			"y,-z,-x;y,z,x;y,x,z;x,-y,-z;x,-z,-y;x,z,y"},
	{itNumber: 216, hallNumber: 512, hallSymbol: "F -4 2 3", shortHM: "F-43m", fullHM: "F -4 3 m",
		ops: "x,y,z;-x,-y,z;-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x,-z,y;" +
			"-x,-z+1/2,y+1/2;-x+1/2,-z,y+1/2;-x+1/2,-z+1/2,y;-x,z,-y;-x,z+1/2,-y+1/2;-x+1/2,z,-y+1/2;" +
			"-x+1/2,z+1/2,-y;-x,y,-z;-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;-x+1/2,y+1/2,-z;-y,-x,z;" +
			"-y,-x+1/2,z+1/2;-y+1/2,-x,z+1/2;-y+1/2,-x+1/2,z;-y,-z,x;-y,-z+1/2,x+1/2;-y+1/2,-z,x+1/2;" +
			"-y+1/2,-z+1/2,x;-y,z,-x;-y,z+1/2,-x+1/2;-y+1/2,z,-x+1/2;-y+1/2,z+1/2,-x;-y,x,-z;" +
			"-y,x+1/2,-z+1/2;-y+1/2,x,-z+1/2;-y+1/2,x+1/2,-z;-z,-x,y;-z,-x+1/2,y+1/2;-z+1/2,-x,y+1/2;" +
			"-z+1/2,-x+1/2,y;-z,-y,x;-z,-y+1/2,x+1/2;-z+1/2,-y,x+1/2;-z+1/2,-y+1/2,x;-z,y,-x;" +
			"-z,y+1/2,-x+1/2;-z+1/2,y,-x+1/2;-z+1/2,y+1/2,-x;-z,x,-y;-z,x+1/2,-y+1/2;-z+1/2,x,-y+1/2;" +
			"-z+1/2,x+1/2,-y;z,-x,-y;z,-x+1/2,-y+1/2;z+1/2,-x,-y+1/2;z+1/2,-x+1/2,-y;z,-y,-x;" +
			"z,-y+1/2,-x+1/2;z+1/2,-y,-x+1/2;z+1/2,-y+1/2,-x;z,y,x;z,y+1/2,x+1/2;z+1/2,y,x+1/2;" +
			"z+1/2,y+1/2,x;z,x,y;z,x+1/2,y+1/2;z+1/2,x,y+1/2;z+1/2,x+1/2,y;y,-x,-z;" +
			"y,-x+1/2,-z+1/2;y+1/2,-x,-z+1/2;y+1/2,-x+1/2,-z;y,-z,-x;y,-z+1/2,-x+1/2;y+1/2,-z,-x+1/2;" +
			"y+1/2,-z+1/2,-x;y,z,x;y,z+1/2,x+1/2;y+1/2,z,x+1/2;y+1/2,z+1/2,x;y,x,z;" +
			"y,x+1/2,z+1/2;y+1/2,x,z+1/2;y+1/2,x+1/2,z;x,-y,-z;x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;" +
			"x+1/2,-y+1/2,-z;x,-z,-y;x,-z+1/2,-y+1/2;x+1/2,-z,-y+1/2;x+1/2,-z+1/2,-y;x,z,y;" +
			"x,z+1/2,y+1/2;x+1/2,z,y+1/2;x+1/2,z+1/2,y;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 217, hallNumber: 513, hallSymbol: "I -4 2 3", shortHM: "I-43m", fullHM: "I -4 3 m",
		ops: "x,y,z;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,-z,y;-x+1/2,-z+1/2,y+1/2;-x,z,-y;" +
			"-x+1/2,z+1/2,-y+1/2;-x,y,-z;-x+1/2,y+1/2,-z+1/2;-y,-x,z;-y+1/2,-x+1/2,z+1/2;-y,-z,x;" +
			"-y+1/2,-z+1/2,x+1/2;-y,z,-x;-y+1/2,z+1/2,-x+1/2;-y,x,-z;-y+1/2,x+1/2,-z+1/2;-z,-x,y;" +
			"-z+1/2,-x+1/2,y+1/2;-z,-y,x;-z+1/2,-y+1/2,x+1/2;-z,y,-x;-z+1/2,y+1/2,-x+1/2;-z,x,-y;" +
			"-z+1/2,x+1/2,-y+1/2;z,-x,-y;z+1/2,-x+1/2,-y+1/2;z,-y,-x;z+1/2,-y+1/2,-x+1/2;z,y,x;" +
			"z+1/2,y+1/2,x+1/2;z,x,y;z+1/2,x+1/2,y+1/2;y,-x,-z;y+1/2,-x+1/2,-z+1/2;y,-z,-x;" +
			"y+1/2,-z+1/2,-x+1/2;y,z,x;y+1/2,z+1/2,x+1/2;y,x,z;y+1/2,x+1/2,z+1/2;x,-y,-z;" +
			"x+1/2,-y+1/2,-z+1/2;x,-z,-y;x+1/2,-z+1/2,-y+1/2;x,z,y;x+1/2,z+1/2,y+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 218, hallNumber: 514, hallSymbol: "P -4n 2 3", shortHM: "P-43n", fullHM: "P -4 3 n",
		ops: "x,y,z;-x,-y,z;-x+1/2,-z+1/2,y+1/2;-x+1/2,z+1/2,-y+1/2;-x,y,-z;-y+1/2,-x+1/2,z+1/2;" +
			"-y,-z,x;-y,z,-x;-y+1/2,x+1/2,-z+1/2;-z,-x,y;-z+1/2,-y+1/2,x+1/2;-z+1/2,y+1/2,-x+1/2;" +
			"-z,x,-y;z,-x,-y;z+1/2,-y+1/2,-x+1/2;z+1/2,y+1/2,x+1/2;z,x,y;y+1/2,-x+1/2,-z+1/2;" +
			"y,-z,-x;y,z,x;y+1/2,x+1/2,z+1/2;x,-y,-z;x+1/2,-z+1/2,-y+1/2;x+1/2,z+1/2,y+1/2"},
	{itNumber: 219, hallNumber: 515, hallSymbol: "F -4a 2 3", shortHM: "F-43c", fullHM: "F -4 3 c",
		ops: "x,y,z;-x,-y,z;-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x,-z,y+1/2;" +
			"-x,-z+1/2,y;-x+1/2,-z,y;-x+1/2,-z+1/2,y+1/2;-x,z,-y+1/2;-x,z+1/2,-y;-x+1/2,z,-y;" +
			"-x+1/2,z+1/2,-y+1/2;-x,y,-z;-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;-x+1/2,y+1/2,-z;-y,-x,z+1/2;" +
			"-y,-x+1/2,z;-y+1/2,-x,z;-y+1/2,-x+1/2,z+1/2;-y,-z,x;-y,-z+1/2,x+1/2;-y+1/2,-z,x+1/2;" +
			"-y+1/2,-z+1/2,x;-y,z,-x;-y,z+1/2,-x+1/2;-y+1/2,z,-x+1/2;-y+1/2,z+1/2,-x;-y,x,-z+1/2;" +
			"-y,x+1/2,-z;-y+1/2,x,-z;-y+1/2,x+1/2,-z+1/2;-z,-x,y;-z,-x+1/2,y+1/2;-z+1/2,-x,y+1/2;" +
			"-z+1/2,-x+1/2,y;-z,-y,x+1/2;-z,-y+1/2,x;-z+1/2,-y,x;-z+1/2,-y+1/2,x+1/2;-z,y,-x+1/2;" +
			"-z,y+1/2,-x;-z+1/2,y,-x;-z+1/2,y+1/2,-x+1/2;-z,x,-y;-z,x+1/2,-y+1/2;-z+1/2,x,-y+1/2;" +
			"-z+1/2,x+1/2,-y;z,-x,-y;z,-x+1/2,-y+1/2;z+1/2,-x,-y+1/2;z+1/2,-x+1/2,-y;z,-y,-x+1/2;" +
			"z,-y+1/2,-x;z+1/2,-y,-x;z+1/2,-y+1/2,-x+1/2;z,y,x+1/2;z,y+1/2,x;z+1/2,y,x;" +
			"z+1/2,y+1/2,x+1/2;z,x,y;z,x+1/2,y+1/2;z+1/2,x,y+1/2;z+1/2,x+1/2,y;y,-x,-z+1/2;" +
			"y,-x+1/2,-z;y+1/2,-x,-z;y+1/2,-x+1/2,-z+1/2;y,-z,-x;y,-z+1/2,-x+1/2;y+1/2,-z,-x+1/2;" +
			"y+1/2,-z+1/2,-x;y,z,x;y,z+1/2,x+1/2;y+1/2,z,x+1/2;y+1/2,z+1/2,x;y,x,z+1/2;" +
			"y,x+1/2,z;y+1/2,x,z;y+1/2,x+1/2,z+1/2;x,-y,-z;x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;" +
			"x+1/2,-y+1/2,-z;x,-z,-y+1/2;x,-z+1/2,-y;x+1/2,-z,-y;x+1/2,-z+1/2,-y+1/2;x,z,y+1/2;" +
			"x,z+1/2,y;x+1/2,z,y;x+1/2,z+1/2,y+1/2;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 220, hallNumber: 516, hallSymbol: "I -4bd 2c 3", shortHM: "I-43d", fullHM: "I -4 3 d",
		ops: "x,y,z;-x,-y+1/2,z;-x+1/2,-y,z+1/2;-x+1/4,-z+3/4,y+3/4;-x+3/4,-z+1/4,y+1/4;-x+1/4,z+1/4,-y+3/4;" +
			"-x+3/4,z+3/4,-y+1/4;-x,y+1/2,-z+1/2;-x+1/2,y,-z;-y+1/4,-x+3/4,z+3/4;-y+3/4,-x+1/4,z+1/4;-y,-z+1/2,x;" +
			"-y+1/2,-z,x+1/2;-y,z+1/2,-x+1/2;-y+1/2,z,-x;-y+1/4,x+1/4,-z+3/4;-y+3/4,x+3/4,-z+1/4;-z,-x+1/2,y;" +
			"-z+1/2,-x,y+1/2;-z+1/4,-y+3/4,x+3/4;-z+3/4,-y+1/4,x+1/4;-z+1/4,y+1/4,-x+3/4;-z+3/4,y+3/4,-x+1/4;-z,x+1/2,-y+1/2;" +
			"-z+1/2,x,-y;z,-x,-y+1/2;z+1/2,-x+1/2,-y;z+1/4,-y+3/4,-x+1/4;z+3/4,-y+1/4,-x+3/4;z+1/4,y+1/4,x+1/4;" +
			"z+3/4,y+3/4,x+3/4;z,x,y;z+1/2,x+1/2,y+1/2;y+1/4,-x+3/4,-z+1/4;y+3/4,-x+1/4,-z+3/4;y,-z,-x+1/2;" +
			"y+1/2,-z+1/2,-x;y,z,x;y+1/2,z+1/2,x+1/2;y+1/4,x+1/4,z+1/4;y+3/4,x+3/4,z+3/4;x,-y,-z+1/2;" +
			"x+1/2,-y+1/2,-z;x+1/4,-z+3/4,-y+1/4;x+3/4,-z+1/4,-y+3/4;x+1/4,z+1/4,y+1/4;x+3/4,z+3/4,y+3/4;x+1/2,y+1/2,z+1/2"},
	{itNumber: 221, hallNumber: 517, hallSymbol: "-P 4 2 3", shortHM: "Pm-3m", fullHM: "P 4/m -3 2/m",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x,-z,-y;-x,-z,y;-x,z,-y;" +
			"-x,z,y;-x,y,-z;-x,y,z;-y,-x,-z;-y,-x,z;-y,-z,-x;" +
			"-y,-z,x;-y,z,-x;-y,z,x;-y,x,-z;-y,x,z;-z,-x,-y;" +
			"-z,-x,y;-z,-y,-x;-z,-y,x;-z,y,-x;-z,y,x;-z,x,-y;" +
			"-z,x,y;z,-x,-y;z,-x,y;z,-y,-x;z,-y,x;z,y,-x;" +
			"z,y,x;z,x,-y;z,x,y;y,-x,-z;y,-x,z;y,-z,-x;" +
			"y,-z,x;y,z,-x;y,z,x;y,x,-z;y,x,z;x,-y,-z;" +
			"x,-y,z;x,-z,-y;x,-z,y;x,z,-y;x,z,y;x,y,-z"},
	{itNumber: 222, hallNumber: 518, hallSymbol: "P 4 2 3 -1n", shortHM: "Pn-3n", fullHM: "P 4/n -3 2/n",
		ops: "x,y,z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x,-z,-y;-x+1/2,-z+1/2,y+1/2;-x+1/2,z+1/2,-y+1/2;" +
			"-x,z,y;-x,y,-z;-x+1/2,y+1/2,z+1/2;-y,-x,-z;-y+1/2,-x+1/2,z+1/2;-y+1/2,-z+1/2,-x+1/2;" +
			"-y,-z,x;-y,z,-x;-y+1/2,z+1/2,x+1/2;-y+1/2,x+1/2,-z+1/2;-y,x,z;-z+1/2,-x+1/2,-y+1/2;" +
			"-z,-x,y;-z,-y,-x;-z+1/2,-y+1/2,x+1/2;-z+1/2,y+1/2,-x+1/2;-z,y,x;-z,x,-y;" +
			"-z+1/2,x+1/2,y+1/2;z,-x,-y;z+1/2,-x+1/2,y+1/2;z+1/2,-y+1/2,-x+1/2;z,-y,x;z,y,-x;" +
			"z+1/2,y+1/2,x+1/2;z+1/2,x+1/2,-y+1/2;z,x,y;y+1/2,-x+1/2,-z+1/2;y,-x,z;y,-z,-x;" +
			"y+1/2,-z+1/2,x+1/2;y+1/2,z+1/2,-x+1/2;y,z,x;y,x,-z;y+1/2,x+1/2,z+1/2;x,-y,-z;" +
			"x+1/2,-y+1/2,z+1/2;x+1/2,-z+1/2,-y+1/2;x,-z,y;x,z,-y;x+1/2,z+1/2,y+1/2;x+1/2,y+1/2,-z+1/2"},
	{itNumber: 223, hallNumber: 520, hallSymbol: "-P 4n 2 3", shortHM: "Pm-3n", fullHM: "P 4_2/m -3 2/n",
		ops: "x,y,z;-x,-y,-z;-x,-y,z;-x+1/2,-z+1/2,-y+1/2;-x+1/2,-z+1/2,y+1/2;-x+1/2,z+1/2,-y+1/2;" +
			"-x+1/2,z+1/2,y+1/2;-x,y,-z;-x,y,z;-y+1/2,-x+1/2,-z+1/2;-y+1/2,-x+1/2,z+1/2;-y,-z,-x;" +
			"-y,-z,x;-y,z,-x;-y,z,x;-y+1/2,x+1/2,-z+1/2;-y+1/2,x+1/2,z+1/2;-z,-x,-y;" +
			"-z,-x,y;-z+1/2,-y+1/2,-x+1/2;-z+1/2,-y+1/2,x+1/2;-z+1/2,y+1/2,-x+1/2;-z+1/2,y+1/2,x+1/2;-z,x,-y;" +
			"-z,x,y;z,-x,-y;z,-x,y;z+1/2,-y+1/2,-x+1/2;z+1/2,-y+1/2,x+1/2;z+1/2,y+1/2,-x+1/2;" +
			"z+1/2,y+1/2,x+1/2;z,x,-y;z,x,y;y+1/2,-x+1/2,-z+1/2;y+1/2,-x+1/2,z+1/2;y,-z,-x;" +
			"y,-z,x;y,z,-x;y,z,x;y+1/2,x+1/2,-z+1/2;y+1/2,x+1/2,z+1/2;x,-y,-z;" +
			"x,-y,z;x+1/2,-z+1/2,-y+1/2;x+1/2,-z+1/2,y+1/2;x+1/2,z+1/2,-y+1/2;x+1/2,z+1/2,y+1/2;x,y,-z"},
	{itNumber: 224, hallNumber: 521, hallSymbol: "P 4n 2 3 -1n", shortHM: "Pn-3m", fullHM: "P 4_2/n -3 2/m",
		ops: "x,y,z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x+1/2,-z+1/2,-y+1/2;-x,-z,y;-x,z,-y;" +
			"-x+1/2,z+1/2,y+1/2;-x,y,-z;-x+1/2,y+1/2,z+1/2;-y+1/2,-x+1/2,-z+1/2;-y,-x,z;-y+1/2,-z+1/2,-x+1/2;" +
			"-y,-z,x;-y,z,-x;-y+1/2,z+1/2,x+1/2;-y,x,-z;-y+1/2,x+1/2,z+1/2;-z+1/2,-x+1/2,-y+1/2;" +
			"-z,-x,y;-z+1/2,-y+1/2,-x+1/2;-z,-y,x;-z,y,-x;-z+1/2,y+1/2,x+1/2;-z,x,-y;" +
			"-z+1/2,x+1/2,y+1/2;z,-x,-y;z+1/2,-x+1/2,y+1/2;z,-y,-x;z+1/2,-y+1/2,x+1/2;z+1/2,y+1/2,-x+1/2;" +
			"z,y,x;z+1/2,x+1/2,-y+1/2;z,x,y;y,-x,-z;y+1/2,-x+1/2,z+1/2;y,-z,-x;" +
			"y+1/2,-z+1/2,x+1/2;y+1/2,z+1/2,-x+1/2;y,z,x;y+1/2,x+1/2,-z+1/2;y,x,z;x,-y,-z;" +
			"x+1/2,-y+1/2,z+1/2;x,-z,-y;x+1/2,-z+1/2,y+1/2;x+1/2,z+1/2,-y+1/2;x,z,y;x+1/2,y+1/2,-z+1/2"},
	{itNumber: 225, hallNumber: 523, hallSymbol: "-F 4 2 3", shortHM: "Fm-3m", fullHM: "F 4/m -3 2/m",
		ops: "x,y,z;-x,-y,-z;-x,-y+1/2,-z+1/2;-x+1/2,-y,-z+1/2;-x+1/2,-y+1/2,-z;-x,-y,z;" +
			"-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x,-z,-y;-x,-z+1/2,-y+1/2;-x+1/2,-z,-y+1/2;" +
			"-x+1/2,-z+1/2,-y;-x,-z,y;-x,-z+1/2,y+1/2;-x+1/2,-z,y+1/2;-x+1/2,-z+1/2,y;-x,z,-y;" +
			"-x,z+1/2,-y+1/2;-x+1/2,z,-y+1/2;-x+1/2,z+1/2,-y;-x,z,y;-x,z+1/2,y+1/2;-x+1/2,z,y+1/2;" +
			"-x+1/2,z+1/2,y;-x,y,-z;-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;-x+1/2,y+1/2,-z;-x,y,z;" +
			"-x,y+1/2,z+1/2;-x+1/2,y,z+1/2;-x+1/2,y+1/2,z;-y,-x,-z;-y,-x+1/2,-z+1/2;-y+1/2,-x,-z+1/2;" +
			"-y+1/2,-x+1/2,-z;-y,-x,z;-y,-x+1/2,z+1/2;-y+1/2,-x,z+1/2;-y+1/2,-x+1/2,z;-y,-z,-x;" +
			"-y,-z+1/2,-x+1/2;-y+1/2,-z,-x+1/2;-y+1/2,-z+1/2,-x;-y,-z,x;-y,-z+1/2,x+1/2;-y+1/2,-z,x+1/2;" +
			"-y+1/2,-z+1/2,x;-y,z,-x;-y,z+1/2,-x+1/2;-y+1/2,z,-x+1/2;-y+1/2,z+1/2,-x;-y,z,x;" +
			"-y,z+1/2,x+1/2;-y+1/2,z,x+1/2;-y+1/2,z+1/2,x;-y,x,-z;-y,x+1/2,-z+1/2;-y+1/2,x,-z+1/2;" +
			"-y+1/2,x+1/2,-z;-y,x,z;-y,x+1/2,z+1/2;-y+1/2,x,z+1/2;-y+1/2,x+1/2,z;-z,-x,-y;" +
			"-z,-x+1/2,-y+1/2;-z+1/2,-x,-y+1/2;-z+1/2,-x+1/2,-y;-z,-x,y;-z,-x+1/2,y+1/2;-z+1/2,-x,y+1/2;" +
			"-z+1/2,-x+1/2,y;-z,-y,-x;-z,-y+1/2,-x+1/2;-z+1/2,-y,-x+1/2;-z+1/2,-y+1/2,-x;-z,-y,x;" +
			"-z,-y+1/2,x+1/2;-z+1/2,-y,x+1/2;-z+1/2,-y+1/2,x;-z,y,-x;-z,y+1/2,-x+1/2;-z+1/2,y,-x+1/2;" +
			"-z+1/2,y+1/2,-x;-z,y,x;-z,y+1/2,x+1/2;-z+1/2,y,x+1/2;-z+1/2,y+1/2,x;-z,x,-y;" +
			"-z,x+1/2,-y+1/2;-z+1/2,x,-y+1/2;-z+1/2,x+1/2,-y;-z,x,y;-z,x+1/2,y+1/2;-z+1/2,x,y+1/2;" +
			"-z+1/2,x+1/2,y;z,-x,-y;z,-x+1/2,-y+1/2;z+1/2,-x,-y+1/2;z+1/2,-x+1/2,-y;z,-x,y;" +
			"z,-x+1/2,y+1/2;z+1/2,-x,y+1/2;z+1/2,-x+1/2,y;z,-y,-x;z,-y+1/2,-x+1/2;z+1/2,-y,-x+1/2;" +
			"z+1/2,-y+1/2,-x;z,-y,x;z,-y+1/2,x+1/2;z+1/2,-y,x+1/2;z+1/2,-y+1/2,x;z,y,-x;" +
			"z,y+1/2,-x+1/2;z+1/2,y,-x+1/2;z+1/2,y+1/2,-x;z,y,x;z,y+1/2,x+1/2;z+1/2,y,x+1/2;" +
			"z+1/2,y+1/2,x;z,x,-y;z,x+1/2,-y+1/2;z+1/2,x,-y+1/2;z+1/2,x+1/2,-y;z,x,y;" +
			"z,x+1/2,y+1/2;z+1/2,x,y+1/2;z+1/2,x+1/2,y;y,-x,-z;y,-x+1/2,-z+1/2;y+1/2,-x,-z+1/2;" +
			"y+1/2,-x+1/2,-z;y,-x,z;y,-x+1/2,z+1/2;y+1/2,-x,z+1/2;y+1/2,-x+1/2,z;y,-z,-x;" +
			"y,-z+1/2,-x+1/2;y+1/2,-z,-x+1/2;y+1/2,-z+1/2,-x;y,-z,x;y,-z+1/2,x+1/2;y+1/2,-z,x+1/2;" +
			"y+1/2,-z+1/2,x;y,z,-x;y,z+1/2,-x+1/2;y+1/2,z,-x+1/2;y+1/2,z+1/2,-x;y,z,x;" +
			"y,z+1/2,x+1/2;y+1/2,z,x+1/2;y+1/2,z+1/2,x;y,x,-z;y,x+1/2,-z+1/2;y+1/2,x,-z+1/2;" +
			"y+1/2,x+1/2,-z;y,x,z;y,x+1/2,z+1/2;y+1/2,x,z+1/2;y+1/2,x+1/2,z;x,-y,-z;" +
			"x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;x+1/2,-y+1/2,-z;x,-y,z;x,-y+1/2,z+1/2;x+1/2,-y,z+1/2;" +
			"x+1/2,-y+1/2,z;x,-z,-y;x,-z+1/2,-y+1/2;x+1/2,-z,-y+1/2;x+1/2,-z+1/2,-y;x,-z,y;" +
			"x,-z+1/2,y+1/2;x+1/2,-z,y+1/2;x+1/2,-z+1/2,y;x,z,-y;x,z+1/2,-y+1/2;x+1/2,z,-y+1/2;" +
			"x+1/2,z+1/2,-y;x,z,y;x,z+1/2,y+1/2;x+1/2,z,y+1/2;x+1/2,z+1/2,y;x,y,-z;" +
			"x,y+1/2,-z+1/2;x+1/2,y,-z+1/2;x+1/2,y+1/2,-z;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 226, hallNumber: 524, hallSymbol: "-F 4a 2 3", shortHM: "Fm-3c", fullHM: "F 4/m -3 2/c",
		ops: "x,y,z;-x,-y,-z;-x,-y+1/2,-z+1/2;-x+1/2,-y,-z+1/2;-x+1/2,-y+1/2,-z;-x,-y,z;" +
			"-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x,-z,-y+1/2;-x,-z+1/2,-y;-x+1/2,-z,-y;" +
			"-x+1/2,-z+1/2,-y+1/2;-x,-z,y+1/2;-x,-z+1/2,y;-x+1/2,-z,y;-x+1/2,-z+1/2,y+1/2;-x,z,-y+1/2;" +
			"-x,z+1/2,-y;-x+1/2,z,-y;-x+1/2,z+1/2,-y+1/2;-x,z,y+1/2;-x,z+1/2,y;-x+1/2,z,y;" +
			"-x+1/2,z+1/2,y+1/2;-x,y,-z;-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;-x+1/2,y+1/2,-z;-x,y,z;" +
			"-x,y+1/2,z+1/2;-x+1/2,y,z+1/2;-x+1/2,y+1/2,z;-y,-x,-z+1/2;-y,-x+1/2,-z;-y+1/2,-x,-z;" +
			"-y+1/2,-x+1/2,-z+1/2;-y,-x,z+1/2;-y,-x+1/2,z;-y+1/2,-x,z;-y+1/2,-x+1/2,z+1/2;-y,-z,-x;" +
			"-y,-z+1/2,-x+1/2;-y+1/2,-z,-x+1/2;-y+1/2,-z+1/2,-x;-y,-z,x;-y,-z+1/2,x+1/2;-y+1/2,-z,x+1/2;" +
			"-y+1/2,-z+1/2,x;-y,z,-x;-y,z+1/2,-x+1/2;-y+1/2,z,-x+1/2;-y+1/2,z+1/2,-x;-y,z,x;" +
			"-y,z+1/2,x+1/2;-y+1/2,z,x+1/2;-y+1/2,z+1/2,x;-y,x,-z+1/2;-y,x+1/2,-z;-y+1/2,x,-z;" +
			"-y+1/2,x+1/2,-z+1/2;-y,x,z+1/2;-y,x+1/2,z;-y+1/2,x,z;-y+1/2,x+1/2,z+1/2;-z,-x,-y;" +
			"-z,-x+1/2,-y+1/2;-z+1/2,-x,-y+1/2;-z+1/2,-x+1/2,-y;-z,-x,y;-z,-x+1/2,y+1/2;-z+1/2,-x,y+1/2;" +
			"-z+1/2,-x+1/2,y;-z,-y,-x+1/2;-z,-y+1/2,-x;-z+1/2,-y,-x;-z+1/2,-y+1/2,-x+1/2;-z,-y,x+1/2;" +
			"-z,-y+1/2,x;-z+1/2,-y,x;-z+1/2,-y+1/2,x+1/2;-z,y,-x+1/2;-z,y+1/2,-x;-z+1/2,y,-x;" +
			"-z+1/2,y+1/2,-x+1/2;-z,y,x+1/2;-z,y+1/2,x;-z+1/2,y,x;-z+1/2,y+1/2,x+1/2;-z,x,-y;" +
			"-z,x+1/2,-y+1/2;-z+1/2,x,-y+1/2;-z+1/2,x+1/2,-y;-z,x,y;-z,x+1/2,y+1/2;-z+1/2,x,y+1/2;" +
			"-z+1/2,x+1/2,y;z,-x,-y;z,-x+1/2,-y+1/2;z+1/2,-x,-y+1/2;z+1/2,-x+1/2,-y;z,-x,y;" +
			"z,-x+1/2,y+1/2;z+1/2,-x,y+1/2;z+1/2,-x+1/2,y;z,-y,-x+1/2;z,-y+1/2,-x;z+1/2,-y,-x;" +
			"z+1/2,-y+1/2,-x+1/2;z,-y,x+1/2;z,-y+1/2,x;z+1/2,-y,x;z+1/2,-y+1/2,x+1/2;z,y,-x+1/2;" +
			"z,y+1/2,-x;z+1/2,y,-x;z+1/2,y+1/2,-x+1/2;z,y,x+1/2;z,y+1/2,x;z+1/2,y,x;" +
			"z+1/2,y+1/2,x+1/2;z,x,-y;z,x+1/2,-y+1/2;z+1/2,x,-y+1/2;z+1/2,x+1/2,-y;z,x,y;" +
			"z,x+1/2,y+1/2;z+1/2,x,y+1/2;z+1/2,x+1/2,y;y,-x,-z+1/2;y,-x+1/2,-z;y+1/2,-x,-z;" +
			"y+1/2,-x+1/2,-z+1/2;y,-x,z+1/2;y,-x+1/2,z;y+1/2,-x,z;y+1/2,-x+1/2,z+1/2;y,-z,-x;" +
			"y,-z+1/2,-x+1/2;y+1/2,-z,-x+1/2;y+1/2,-z+1/2,-x;y,-z,x;y,-z+1/2,x+1/2;y+1/2,-z,x+1/2;" +
			"y+1/2,-z+1/2,x;y,z,-x;y,z+1/2,-x+1/2;y+1/2,z,-x+1/2;y+1/2,z+1/2,-x;y,z,x;" +
			"y,z+1/2,x+1/2;y+1/2,z,x+1/2;y+1/2,z+1/2,x;y,x,-z+1/2;y,x+1/2,-z;y+1/2,x,-z;" +
			"y+1/2,x+1/2,-z+1/2;y,x,z+1/2;y,x+1/2,z;y+1/2,x,z;y+1/2,x+1/2,z+1/2;x,-y,-z;" +
			"x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;x+1/2,-y+1/2,-z;x,-y,z;x,-y+1/2,z+1/2;x+1/2,-y,z+1/2;" +
			"x+1/2,-y+1/2,z;x,-z,-y+1/2;x,-z+1/2,-y;x+1/2,-z,-y;x+1/2,-z+1/2,-y+1/2;x,-z,y+1/2;" +
			"x,-z+1/2,y;x+1/2,-z,y;x+1/2,-z+1/2,y+1/2;x,z,-y+1/2;x,z+1/2,-y;x+1/2,z,-y;" +
			"x+1/2,z+1/2,-y+1/2;x,z,y+1/2;x,z+1/2,y;x+1/2,z,y;x+1/2,z+1/2,y+1/2;x,y,-z;" +
			"x,y+1/2,-z+1/2;x+1/2,y,-z+1/2;x+1/2,y+1/2,-z;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 227, hallNumber: 525, hallSymbol: "F 4d 2 3 -1d", shortHM: "Fd-3m", fullHM: "F 4_1/d -3 2/m",
		ops: "x,y,z;-x+1/4,-y+1/4,-z+1/4;-x+1/4,-y+3/4,-z+3/4;-x+3/4,-y+1/4,-z+3/4;-x+3/4,-y+3/4,-z+1/4;-x,-y,z;" +
			"-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x+1/4,-z+1/4,-y+1/4;-x+1/4,-z+3/4,-y+3/4;-x+3/4,-z+1/4,-y+3/4;" +
			"-x+3/4,-z+3/4,-y+1/4;-x,-z,y;-x,-z+1/2,y+1/2;-x+1/2,-z,y+1/2;-x+1/2,-z+1/2,y;-x,z,-y;" +
			"-x,z+1/2,-y+1/2;-x+1/2,z,-y+1/2;-x+1/2,z+1/2,-y;-x+1/4,z+1/4,y+1/4;-x+1/4,z+3/4,y+3/4;-x+3/4,z+1/4,y+3/4;" +
			"-x+3/4,z+3/4,y+1/4;-x,y,-z;-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;-x+1/2,y+1/2,-z;-x+1/4,y+1/4,z+1/4;" +
			"-x+1/4,y+3/4,z+3/4;-x+3/4,y+1/4,z+3/4;-x+3/4,y+3/4,z+1/4;-y+1/4,-x+1/4,-z+1/4;-y+1/4,-x+3/4,-z+3/4;-y+3/4,-x+1/4,-z+3/4;" +
			"-y+3/4,-x+3/4,-z+1/4;-y,-x,z;-y,-x+1/2,z+1/2;-y+1/2,-x,z+1/2;-y+1/2,-x+1/2,z;-y+1/4,-z+1/4,-x+1/4;" +
			"-y+1/4,-z+3/4,-x+3/4;-y+3/4,-z+1/4,-x+3/4;-y+3/4,-z+3/4,-x+1/4;-y,-z,x;-y,-z+1/2,x+1/2;-y+1/2,-z,x+1/2;" +
			"-y+1/2,-z+1/2,x;-y,z,-x;-y,z+1/2,-x+1/2;-y+1/2,z,-x+1/2;-y+1/2,z+1/2,-x;-y+1/4,z+1/4,x+1/4;" +
			"-y+1/4,z+3/4,x+3/4;-y+3/4,z+1/4,x+3/4;-y+3/4,z+3/4,x+1/4;-y,x,-z;-y,x+1/2,-z+1/2;-y+1/2,x,-z+1/2;" +
			"-y+1/2,x+1/2,-z;-y+1/4,x+1/4,z+1/4;-y+1/4,x+3/4,z+3/4;-y+3/4,x+1/4,z+3/4;-y+3/4,x+3/4,z+1/4;-z+1/4,-x+1/4,-y+1/4;" +
			"-z+1/4,-x+3/4,-y+3/4;-z+3/4,-x+1/4,-y+3/4;-z+3/4,-x+3/4,-y+1/4;-z,-x,y;-z,-x+1/2,y+1/2;-z+1/2,-x,y+1/2;" +
			"-z+1/2,-x+1/2,y;-z+1/4,-y+1/4,-x+1/4;-z+1/4,-y+3/4,-x+3/4;-z+3/4,-y+1/4,-x+3/4;-z+3/4,-y+3/4,-x+1/4;-z,-y,x;" +
			"-z,-y+1/2,x+1/2;-z+1/2,-y,x+1/2;-z+1/2,-y+1/2,x;-z,y,-x;-z,y+1/2,-x+1/2;-z+1/2,y,-x+1/2;" +
			"-z+1/2,y+1/2,-x;-z+1/4,y+1/4,x+1/4;-z+1/4,y+3/4,x+3/4;-z+3/4,y+1/4,x+3/4;-z+3/4,y+3/4,x+1/4;-z,x,-y;" +
			"-z,x+1/2,-y+1/2;-z+1/2,x,-y+1/2;-z+1/2,x+1/2,-y;-z+1/4,x+1/4,y+1/4;-z+1/4,x+3/4,y+3/4;-z+3/4,x+1/4,y+3/4;" +
			"-z+3/4,x+3/4,y+1/4;z,-x,-y;z,-x+1/2,-y+1/2;z+1/2,-x,-y+1/2;z+1/2,-x+1/2,-y;z+1/4,-x+1/4,y+1/4;" +
			"z+1/4,-x+3/4,y+3/4;z+3/4,-x+1/4,y+3/4;z+3/4,-x+3/4,y+1/4;z,-y,-x;z,-y+1/2,-x+1/2;z+1/2,-y,-x+1/2;" +
			"z+1/2,-y+1/2,-x;z+1/4,-y+1/4,x+1/4;z+1/4,-y+3/4,x+3/4;z+3/4,-y+1/4,x+3/4;z+3/4,-y+3/4,x+1/4;z+1/4,y+1/4,-x+1/4;" +
			"z+1/4,y+3/4,-x+3/4;z+3/4,y+1/4,-x+3/4;z+3/4,y+3/4,-x+1/4;z,y,x;z,y+1/2,x+1/2;z+1/2,y,x+1/2;" +
			"z+1/2,y+1/2,x;z+1/4,x+1/4,-y+1/4;z+1/4,x+3/4,-y+3/4;z+3/4,x+1/4,-y+3/4;z+3/4,x+3/4,-y+1/4;z,x,y;" +
			"z,x+1/2,y+1/2;z+1/2,x,y+1/2;z+1/2,x+1/2,y;y,-x,-z;y,-x+1/2,-z+1/2;y+1/2,-x,-z+1/2;" +
			"y+1/2,-x+1/2,-z;y+1/4,-x+1/4,z+1/4;y+1/4,-x+3/4,z+3/4;y+3/4,-x+1/4,z+3/4;y+3/4,-x+3/4,z+1/4;y,-z,-x;" +
			"y,-z+1/2,-x+1/2;y+1/2,-z,-x+1/2;y+1/2,-z+1/2,-x;y+1/4,-z+1/4,x+1/4;y+1/4,-z+3/4,x+3/4;y+3/4,-z+1/4,x+3/4;" +
			"y+3/4,-z+3/4,x+1/4;y+1/4,z+1/4,-x+1/4;y+1/4,z+3/4,-x+3/4;y+3/4,z+1/4,-x+3/4;y+3/4,z+3/4,-x+1/4;y,z,x;" +
			"y,z+1/2,x+1/2;y+1/2,z,x+1/2;y+1/2,z+1/2,x;y+1/4,x+1/4,-z+1/4;y+1/4,x+3/4,-z+3/4;y+3/4,x+1/4,-z+3/4;" +
			"y+3/4,x+3/4,-z+1/4;y,x,z;y,x+1/2,z+1/2;y+1/2,x,z+1/2;y+1/2,x+1/2,z;x,-y,-z;" +
			"x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;x+1/2,-y+1/2,-z;x+1/4,-y+1/4,z+1/4;x+1/4,-y+3/4,z+3/4;x+3/4,-y+1/4,z+3/4;" +
			"x+3/4,-y+3/4,z+1/4;x,-z,-y;x,-z+1/2,-y+1/2;x+1/2,-z,-y+1/2;x+1/2,-z+1/2,-y;x+1/4,-z+1/4,y+1/4;" +
			"x+1/4,-z+3/4,y+3/4;x+3/4,-z+1/4,y+3/4;x+3/4,-z+3/4,y+1/4;x+1/4,z+1/4,-y+1/4;x+1/4,z+3/4,-y+3/4;x+3/4,z+1/4,-y+3/4;" +
			"x+3/4,z+3/4,-y+1/4;x,z,y;x,z+1/2,y+1/2;x+1/2,z,y+1/2;x+1/2,z+1/2,y;x+1/4,y+1/4,-z+1/4;" +
			"x+1/4,y+3/4,-z+3/4;x+3/4,y+1/4,-z+3/4;x+3/4,y+3/4,-z+1/4;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 228, hallNumber: 527, hallSymbol: "F 4d 2 3 -1ad", shortHM: "Fd-3c", fullHM: "F 4_1/d -3 2/c",
		ops: "x,y,z;-x+1/4,-y+1/4,-z+3/4;-x+1/4,-y+3/4,-z+1/4;-x+3/4,-y+1/4,-z+1/4;-x+3/4,-y+3/4,-z+3/4;-x,-y,z;" +
			"-x,-y+1/2,z+1/2;-x+1/2,-y,z+1/2;-x+1/2,-y+1/2,z;-x+1/4,-z+1/4,-y+1/4;-x+1/4,-z+3/4,-y+3/4;-x+3/4,-z+1/4,-y+3/4;" +
			"-x+3/4,-z+3/4,-y+1/4;-x,-z,y+1/2;-x,-z+1/2,y;-x+1/2,-z,y;-x+1/2,-z+1/2,y+1/2;-x,z,-y+1/2;" +
			"-x,z+1/2,-y;-x+1/2,z,-y;-x+1/2,z+1/2,-y+1/2;-x+1/4,z+1/4,y+1/4;-x+1/4,z+3/4,y+3/4;-x+3/4,z+1/4,y+3/4;" +
			"-x+3/4,z+3/4,y+1/4;-x,y,-z;-x,y+1/2,-z+1/2;-x+1/2,y,-z+1/2;-x+1/2,y+1/2,-z;-x+1/4,y+1/4,z+3/4;" +
			"-x+1/4,y+3/4,z+1/4;-x+3/4,y+1/4,z+1/4;-x+3/4,y+3/4,z+3/4;-y+1/4,-x+1/4,-z+1/4;-y+1/4,-x+3/4,-z+3/4;-y+3/4,-x+1/4,-z+3/4;" +
			"-y+3/4,-x+3/4,-z+1/4;-y,-x,z+1/2;-y,-x+1/2,z;-y+1/2,-x,z;-y+1/2,-x+1/2,z+1/2;-y+1/4,-z+1/4,-x+3/4;" +
			"-y+1/4,-z+3/4,-x+1/4;-y+3/4,-z+1/4,-x+1/4;-y+3/4,-z+3/4,-x+3/4;-y,-z,x;-y,-z+1/2,x+1/2;-y+1/2,-z,x+1/2;" +
			"-y+1/2,-z+1/2,x;-y,z,-x;-y,z+1/2,-x+1/2;-y+1/2,z,-x+1/2;-y+1/2,z+1/2,-x;-y+1/4,z+1/4,x+3/4;" +
			"-y+1/4,z+3/4,x+1/4;-y+3/4,z+1/4,x+1/4;-y+3/4,z+3/4,x+3/4;-y,x,-z+1/2;-y,x+1/2,-z;-y+1/2,x,-z;" +
			"-y+1/2,x+1/2,-z+1/2;-y+1/4,x+1/4,z+1/4;-y+1/4,x+3/4,z+3/4;-y+3/4,x+1/4,z+3/4;-y+3/4,x+3/4,z+1/4;-z+1/4,-x+1/4,-y+3/4;" +
			"-z+1/4,-x+3/4,-y+1/4;-z+3/4,-x+1/4,-y+1/4;-z+3/4,-x+3/4,-y+3/4;-z,-x,y;-z,-x+1/2,y+1/2;-z+1/2,-x,y+1/2;" +
			"-z+1/2,-x+1/2,y;-z+1/4,-y+1/4,-x+1/4;-z+1/4,-y+3/4,-x+3/4;-z+3/4,-y+1/4,-x+3/4;-z+3/4,-y+3/4,-x+1/4;-z,-y,x+1/2;" +
			"-z,-y+1/2,x;-z+1/2,-y,x;-z+1/2,-y+1/2,x+1/2;-z,y,-x+1/2;-z,y+1/2,-x;-z+1/2,y,-x;" +
			"-z+1/2,y+1/2,-x+1/2;-z+1/4,y+1/4,x+1/4;-z+1/4,y+3/4,x+3/4;-z+3/4,y+1/4,x+3/4;-z+3/4,y+3/4,x+1/4;-z,x,-y;" +
			"-z,x+1/2,-y+1/2;-z+1/2,x,-y+1/2;-z+1/2,x+1/2,-y;-z+1/4,x+1/4,y+3/4;-z+1/4,x+3/4,y+1/4;-z+3/4,x+1/4,y+1/4;" +
			"-z+3/4,x+3/4,y+3/4;z,-x,-y;z,-x+1/2,-y+1/2;z+1/2,-x,-y+1/2;z+1/2,-x+1/2,-y;z+1/4,-x+1/4,y+3/4;" +
			"z+1/4,-x+3/4,y+1/4;z+3/4,-x+1/4,y+1/4;z+3/4,-x+3/4,y+3/4;z,-y,-x+1/2;z,-y+1/2,-x;z+1/2,-y,-x;" +
			"z+1/2,-y+1/2,-x+1/2;z+1/4,-y+1/4,x+1/4;z+1/4,-y+3/4,x+3/4;z+3/4,-y+1/4,x+3/4;z+3/4,-y+3/4,x+1/4;z+1/4,y+1/4,-x+1/4;" +
			"z+1/4,y+3/4,-x+3/4;z+3/4,y+1/4,-x+3/4;z+3/4,y+3/4,-x+1/4;z,y,x+1/2;z,y+1/2,x;z+1/2,y,x;" +
			"z+1/2,y+1/2,x+1/2;z+1/4,x+1/4,-y+3/4;z+1/4,x+3/4,-y+1/4;z+3/4,x+1/4,-y+1/4;z+3/4,x+3/4,-y+3/4;z,x,y;" +
			"z,x+1/2,y+1/2;z+1/2,x,y+1/2;z+1/2,x+1/2,y;y,-x,-z+1/2;y,-x+1/2,-z;y+1/2,-x,-z;" +
			"y+1/2,-x+1/2,-z+1/2;y+1/4,-x+1/4,z+1/4;y+1/4,-x+3/4,z+3/4;y+3/4,-x+1/4,z+3/4;y+3/4,-x+3/4,z+1/4;y,-z,-x;" +
			"y,-z+1/2,-x+1/2;y+1/2,-z,-x+1/2;y+1/2,-z+1/2,-x;y+1/4,-z+1/4,x+3/4;y+1/4,-z+3/4,x+1/4;y+3/4,-z+1/4,x+1/4;" +
			"y+3/4,-z+3/4,x+3/4;y+1/4,z+1/4,-x+3/4;y+1/4,z+3/4,-x+1/4;y+3/4,z+1/4,-x+1/4;y+3/4,z+3/4,-x+3/4;y,z,x;" +
			"y,z+1/2,x+1/2;y+1/2,z,x+1/2;y+1/2,z+1/2,x;y+1/4,x+1/4,-z+1/4;y+1/4,x+3/4,-z+3/4;y+3/4,x+1/4,-z+3/4;" +
			"y+3/4,x+3/4,-z+1/4;y,x,z+1/2;y,x+1/2,z;y+1/2,x,z;y+1/2,x+1/2,z+1/2;x,-y,-z;" +
			"x,-y+1/2,-z+1/2;x+1/2,-y,-z+1/2;x+1/2,-y+1/2,-z;x+1/4,-y+1/4,z+3/4;x+1/4,-y+3/4,z+1/4;x+3/4,-y+1/4,z+1/4;" +
			"x+3/4,-y+3/4,z+3/4;x,-z,-y+1/2;x,-z+1/2,-y;x+1/2,-z,-y;x+1/2,-z+1/2,-y+1/2;x+1/4,-z+1/4,y+1/4;" +
			"x+1/4,-z+3/4,y+3/4;x+3/4,-z+1/4,y+3/4;x+3/4,-z+3/4,y+1/4;x+1/4,z+1/4,-y+1/4;x+1/4,z+3/4,-y+3/4;x+3/4,z+1/4,-y+3/4;" +
			"x+3/4,z+3/4,-y+1/4;x,z,y+1/2;x,z+1/2,y;x+1/2,z,y;x+1/2,z+1/2,y+1/2;x+1/4,y+1/4,-z+3/4;" +
			"x+1/4,y+3/4,-z+1/4;x+3/4,y+1/4,-z+1/4;x+3/4,y+3/4,-z+3/4;x,y+1/2,z+1/2;x+1/2,y,z+1/2;x+1/2,y+1/2,z"},
	{itNumber: 229, hallNumber: 529, hallSymbol: "-I 4 2 3", shortHM: "Im-3m", fullHM: "I 4/m -3 2/m",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z+1/2;-x,-y,z;-x+1/2,-y+1/2,z+1/2;-x,-z,-y;" +
			"-x+1/2,-z+1/2,-y+1/2;-x,-z,y;-x+1/2,-z+1/2,y+1/2;-x,z,-y;-x+1/2,z+1/2,-y+1/2;-x,z,y;" +
			"-x+1/2,z+1/2,y+1/2;-x,y,-z;-x+1/2,y+1/2,-z+1/2;-x,y,z;-x+1/2,y+1/2,z+1/2;-y,-x,-z;" +
			"-y+1/2,-x+1/2,-z+1/2;-y,-x,z;-y+1/2,-x+1/2,z+1/2;-y,-z,-x;-y+1/2,-z+1/2,-x+1/2;-y,-z,x;" +
			"-y+1/2,-z+1/2,x+1/2;-y,z,-x;-y+1/2,z+1/2,-x+1/2;-y,z,x;-y+1/2,z+1/2,x+1/2;-y,x,-z;" +
			"-y+1/2,x+1/2,-z+1/2;-y,x,z;-y+1/2,x+1/2,z+1/2;-z,-x,-y;-z+1/2,-x+1/2,-y+1/2;-z,-x,y;" +
			"-z+1/2,-x+1/2,y+1/2;-z,-y,-x;-z+1/2,-y+1/2,-x+1/2;-z,-y,x;-z+1/2,-y+1/2,x+1/2;-z,y,-x;" +
			"-z+1/2,y+1/2,-x+1/2;-z,y,x;-z+1/2,y+1/2,x+1/2;-z,x,-y;-z+1/2,x+1/2,-y+1/2;-z,x,y;" +
			"-z+1/2,x+1/2,y+1/2;z,-x,-y;z+1/2,-x+1/2,-y+1/2;z,-x,y;z+1/2,-x+1/2,y+1/2;z,-y,-x;" +
			"z+1/2,-y+1/2,-x+1/2;z,-y,x;z+1/2,-y+1/2,x+1/2;z,y,-x;z+1/2,y+1/2,-x+1/2;z,y,x;" +
			"z+1/2,y+1/2,x+1/2;z,x,-y;z+1/2,x+1/2,-y+1/2;z,x,y;z+1/2,x+1/2,y+1/2;y,-x,-z;" +
			"y+1/2,-x+1/2,-z+1/2;y,-x,z;y+1/2,-x+1/2,z+1/2;y,-z,-x;y+1/2,-z+1/2,-x+1/2;y,-z,x;" +
			"y+1/2,-z+1/2,x+1/2;y,z,-x;y+1/2,z+1/2,-x+1/2;y,z,x;y+1/2,z+1/2,x+1/2;y,x,-z;" +
			"y+1/2,x+1/2,-z+1/2;y,x,z;y+1/2,x+1/2,z+1/2;x,-y,-z;x+1/2,-y+1/2,-z+1/2;x,-y,z;" +
			"x+1/2,-y+1/2,z+1/2;x,-z,-y;x+1/2,-z+1/2,-y+1/2;x,-z,y;x+1/2,-z+1/2,y+1/2;x,z,-y;" +
			"x+1/2,z+1/2,-y+1/2;x,z,y;x+1/2,z+1/2,y+1/2;x,y,-z;x+1/2,y+1/2,-z+1/2;x+1/2,y+1/2,z+1/2"},
	{itNumber: 230, hallNumber: 530, hallSymbol: "-I 4bd 2c 3", shortHM: "Ia-3d", fullHM: "I 4_1/a -3 2/d",
		ops: "x,y,z;-x,-y,-z;-x+1/2,-y+1/2,-z+1/2;-x,-y+1/2,z;-x+1/2,-y,z+1/2;-x+1/4,-z+1/4,-y+1/4;" +
			"-x+3/4,-z+3/4,-y+3/4;-x+1/4,-z+3/4,y+3/4;-x+3/4,-z+1/4,y+1/4;-x+1/4,z+1/4,-y+3/4;-x+3/4,z+3/4,-y+1/4;-x+1/4,z+3/4,y+1/4;" +
			"-x+3/4,z+1/4,y+3/4;-x,y+1/2,-z+1/2;-x+1/2,y,-z;-x,y,z+1/2;-x+1/2,y+1/2,z;-y+1/4,-x+1/4,-z+1/4;" +
			"-y+3/4,-x+3/4,-z+3/4;-y+1/4,-x+3/4,z+3/4;-y+3/4,-x+1/4,z+1/4;-y,-z,-x;-y+1/2,-z+1/2,-x+1/2;-y,-z+1/2,x;" +
			"-y+1/2,-z,x+1/2;-y,z+1/2,-x+1/2;-y+1/2,z,-x;-y,z,x+1/2;-y+1/2,z+1/2,x;-y+1/4,x+1/4,-z+3/4;" +
			"-y+3/4,x+3/4,-z+1/4;-y+1/4,x+3/4,z+1/4;-y+3/4,x+1/4,z+3/4;-z,-x,-y;-z+1/2,-x+1/2,-y+1/2;-z,-x+1/2,y;" +
			"-z+1/2,-x,y+1/2;-z+1/4,-y+1/4,-x+1/4;-z+3/4,-y+3/4,-x+3/4;-z+1/4,-y+3/4,x+3/4;-z+3/4,-y+1/4,x+1/4;-z+1/4,y+1/4,-x+3/4;" +
			"-z+3/4,y+3/4,-x+1/4;-z+1/4,y+3/4,x+1/4;-z+3/4,y+1/4,x+3/4;-z,x+1/2,-y+1/2;-z+1/2,x,-y;-z,x,y+1/2;" +
			"-z+1/2,x+1/2,y;z,-x,-y+1/2;z+1/2,-x+1/2,-y;z,-x+1/2,y+1/2;z+1/2,-x,y;z+1/4,-y+3/4,-x+1/4;" +
			"z+3/4,-y+1/4,-x+3/4;z+1/4,-y+1/4,x+3/4;z+3/4,-y+3/4,x+1/4;z+1/4,y+3/4,-x+3/4;z+3/4,y+1/4,-x+1/4;z+1/4,y+1/4,x+1/4;" +
			"z+3/4,y+3/4,x+3/4;z,x+1/2,-y;z+1/2,x,-y+1/2;z,x,y;z+1/2,x+1/2,y+1/2;y+1/4,-x+3/4,-z+1/4;" +
			"y+3/4,-x+1/4,-z+3/4;y+1/4,-x+1/4,z+3/4;y+3/4,-x+3/4,z+1/4;y,-z,-x+1/2;y+1/2,-z+1/2,-x;y,-z+1/2,x+1/2;" +
			"y+1/2,-z,x;y,z+1/2,-x;y+1/2,z,-x+1/2;y,z,x;y+1/2,z+1/2,x+1/2;y+1/4,x+3/4,-z+3/4;" +
			"y+3/4,x+1/4,-z+1/4;y+1/4,x+1/4,z+1/4;y+3/4,x+3/4,z+3/4;x,-y,-z+1/2;x+1/2,-y+1/2,-z;x,-y+1/2,z+1/2;" +
			"x+1/2,-y,z;x+1/4,-z+3/4,-y+1/4;x+3/4,-z+1/4,-y+3/4;x+1/4,-z+1/4,y+3/4;x+3/4,-z+3/4,y+1/4;x+1/4,z+3/4,-y+3/4;" +
			"x+3/4,z+1/4,-y+1/4;x+1/4,z+1/4,y+1/4;x+3/4,z+3/4,y+3/4;x,y+1/2,-z;x+1/2,y,-z+1/2;x+1/2,y+1/2,z+1/2"},
}
