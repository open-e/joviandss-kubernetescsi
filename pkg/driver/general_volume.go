/*
Copyright (c) 2024 Open-E, Inc.
All Rights Reserved.

Licensed under the Apache License, Version 2.0 (the "License"); you may
not use this file except in compliance with the License. You may obtain
a copy of the License at

     http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
License for the specific language governing permissions and limitations
under the License.
*/

package driver

type GeneralVolume struct {
	Name      string
	OVolume   string
	OSnapshot string
	Size      int64
	// BlockSize is the volblocksize of a zvol, in bytes, which a clone
	// keeps; unknownBlockSize when the zvol does not give it. The NFS
	// driver leaves it at 0 (question 105).
	BlockSize int64
}

// unknownBlockSize is the block size of a zvol that does not give its own:
// 1 MiB, which every block size that JovianDSS takes divides.
const unknownBlockSize = 1 << 20

func (gv *GeneralVolume) OriginVolume() string {
	return gv.OVolume
}

func (gv *GeneralVolume) OriginSnapshot() string {
	return gv.OSnapshot
}

func (gv *GeneralVolume) GetSize() int64 {
	return gv.Size
}
